package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	_ "image/png"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

type colorSource struct {
	path       string
	info       clipStats
	still      bool
	matrix     string
	start, end float64
}

func openColorSource(path, interval string, allowImage bool) (colorSource, error) {
	var s colorSource
	abs, e := filepath.Abs(path)
	if e != nil || !regular(abs) {
		return s, fmt.Errorf("找不到本地媒体 %q", path)
	}
	s.path = abs
	ext := strings.ToLower(filepath.Ext(abs))
	if allowImage && (ext == ".png" || ext == ".jpg" || ext == ".jpeg") {
		f, e := os.Open(abs)
		if e != nil {
			return s, e
		}
		defer f.Close()
		c, _, e := image.DecodeConfig(f)
		if e != nil || c.Width <= 0 || c.Height <= 0 || c.Width > 16384 || c.Height > 16384 {
			return s, fmt.Errorf("参考图需要正常的 PNG/JPEG")
		}
		if interval != "" {
			return s, fmt.Errorf("静帧参考图不接受 --ref-range")
		}
		s.still = true
		s.info.Width = c.Width
		s.info.Height = c.Height
		return s, nil
	}
	s.info, e = videoStats(abs)
	if e != nil {
		return s, e
	}
	data, e := exec.Command("ffprobe", "-v", "error", "-protocol_whitelist", "file", "-select_streams", "v:0", "-show_entries", "stream=color_space,color_primaries,color_transfer", "-of", "json", abs).Output()
	var meta struct{ Streams []map[string]string }
	if e != nil || json.Unmarshal(data, &meta) != nil || len(meta.Streams) != 1 {
		return s, fmt.Errorf("无法检查色彩空间")
	}
	tag := meta.Streams[0]
	if !contains("bt709 bt470bg smpte170m unknown", first(tag["color_primaries"], "unknown")) || !contains("bt709 smpte170m iec61966-2-1 unknown", first(tag["color_transfer"], "unknown")) {
		return s, fmt.Errorf("仅支持常规 SDR 视频，请先转换色彩空间")
	}
	switch tag["color_space"] {
	case "bt709":
		s.matrix = "bt709"
	case "smpte170m", "bt470bg":
		s.matrix = "bt601"
	case "", "unknown", "gbr":
		s.matrix = "auto"
	default:
		return s, fmt.Errorf("不支持该色彩矩阵 %s", tag["color_space"])
	}
	s.end = s.info.Seconds
	if interval != "" {
		a, b, ok := strings.Cut(interval, ":")
		start, e1 := seconds(a)
		end, e2 := seconds(b)
		if !ok || e1 != nil || e2 != nil || start >= end || end > s.end+.000001 {
			return s, fmt.Errorf("--ref-range 需为起止秒数，如 2:4，且不能超出参考片时长 %.3f 秒", s.end)
		}
		s.start = start
		s.end = end
	}
	return s, nil
}

func (s colorSource) scale(w, h int) string {
	filter := fmt.Sprintf("scale=%d:%d:flags=bicubic:out_range=full", w, h)
	if s.matrix != "" && s.matrix != "auto" {
		filter += ":in_color_matrix=" + s.matrix
	}
	return filter
}

func mediaError(err error) error {
	if e, ok := err.(*exec.ExitError); ok && len(e.Stderr) > 0 {
		return fmt.Errorf("FFmpeg: %s", strings.TrimSpace(string(e.Stderr[:min(512, len(e.Stderr))])))
	}
	return err
}

func (s colorSource) sample(n, maxSide int) ([]colorFrame, error) {
	k := min(1., float64(maxSide)/float64(max(s.info.Width, s.info.Height)))
	w, h := max(1, int(math.Round(k*float64(s.info.Width)))), max(1, int(math.Round(k*float64(s.info.Height))))
	duration := s.end - s.start
	if s.still {
		n = 1
	} else {
		n = min(n, max(1, int(math.Round(duration*s.info.FPS))))
	}
	args := []string{"-v", "error", "-nostdin", "-threads", "4", "-filter_threads", "2", "-protocol_whitelist", "file"}
	if s.start > 0 {
		args = append(args, "-ss", strconv.FormatFloat(s.start, 'f', 9, 64))
	}
	if !s.still {
		args = append(args, "-t", strconv.FormatFloat(duration, 'f', 9, 64))
	}
	args = append(args, "-i", s.path, "-map", "0:v:0", "-an", "-sn", "-dn")
	vf := s.scale(w, h) + ",format=rgb24"
	if !s.still {
		vf = fmt.Sprintf("setpts=PTS-STARTPTS,fps=%.12f:round=near:eof_action=pass,", float64(n)/duration) + vf
	}
	args = append(args, "-vf", vf, "-frames:v", strconv.Itoa(n), "-fps_mode", "passthrough", "-threads", "1", "-f", "rawvideo", "-")
	data, e := exec.Command("ffmpeg", args...).Output()
	if e != nil {
		return nil, mediaError(e)
	}
	size := w * h * 3
	if len(data) == 0 || len(data)%size != 0 {
		return nil, fmt.Errorf("选段未解出完整帧，请增大取样区间")
	}
	frames := make([]colorFrame, len(data)/size)
	for i := range frames {
		t := s.start + (float64(i)+.5)*duration/float64(n)
		frames[i] = colorFrame{w, h, t, data[i*size : (i+1)*size]}
	}
	return frames, nil
}

func writeColorFile(path string, data []byte) error {
	f, e := os.CreateTemp(filepath.Dir(path), ".vcut-color-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	_, e = f.Write(data)
	if closeErr := f.Close(); e != nil {
		return e
	} else if closeErr != nil {
		return closeErr
	}
	return os.Link(f.Name(), path)
}

func (s colorSource) render(dest string, g colorGrade, mute bool, n int, plan *adaptivePlan) (M, error) {
	work, e := os.MkdirTemp(filepath.Dir(dest), ".vcut-color-")
	if e != nil {
		return nil, e
	}
	defer os.RemoveAll(work)
	args := []string{"-v", "error", "-nostdin", "-n", "-protocol_whitelist", "file", "-i", s.path}
	pre := s.scale(s.info.Width, s.info.Height) + ",format=gbrp16le"
	post := "scale=out_color_matrix=bt709:out_range=tv,format=yuv420p"
	if plan == nil {
		var cube bytes.Buffer
		if e = g.cube(&cube); e != nil {
			return nil, e
		}
		if e = writeColorFile(filepath.Join(work, "look.cube"), cube.Bytes()); e != nil {
			return nil, e
		}
		args = append(args, "-map", "0:v:0", "-vf", pre+",lut3d=file=look.cube:interp=tetrahedral,"+post)
	} else {
		// Hald coordinates are packed RGB. Planar GBR permutes channels on some FFmpeg builds.
		post = finishGraph(plan.recipe.Style, plan.recipe.Strength, s.info.Width, s.info.Height) + post + textureGraph(plan.recipe.Style, plan.recipe.Strength)
		graph := "[0:v:0]" + s.scale(s.info.Width, s.info.Height) + ",format=rgb48le[src];[1:v]format=rgb48le[lut];[src][lut]haldclut=clut=all:interp=tetrahedral:ts_sync_mode=nearest," + post + "[graded]"
		args = append(args, "-f", "rawvideo", "-pixel_format", "rgb48le", "-video_size", "125x125", "-framerate", fmt.Sprintf("%.10f", plan.fps), "-itsoffset", fmt.Sprintf("%.9f", plan.delay), "-i", "pipe:0", "-filter_complex", graph, "-map", "[graded]")
	}
	args = append(args, "-map_metadata", "-1", "-map_chapters", "-1",
		"-c:v", "libx264", "-preset", "veryfast", "-crf", "16", "-colorspace", "bt709", "-color_trc", "bt709", "-color_primaries", "bt709", "-color_range", "tv", "-fps_mode:v", "passthrough")
	if mute || !s.info.Audio {
		args = append(args, "-an")
	} else {
		args = append(args, "-map", "0:a?", "-c:a", "copy")
	}
	args = append(args, "-movflags", "+faststart", "output.mp4")
	cmd := exec.Command("ffmpeg", args...)
	cmd.Dir = work
	if plan != nil {
		cmd.Stdin = &haldStream{grades: plan.grades}
	}
	if _, e = cmd.Output(); e != nil {
		return nil, mediaError(e)
	}
	tmp := filepath.Join(work, "output.mp4")
	result, e := openColorSource(tmp, "", false)
	if e != nil {
		return nil, e
	}
	a, b := s.info, result.info
	if b.Width != a.Width || b.Height != a.Height || b.Audio != (a.Audio && !mute) || a.Frames > 0 && b.Frames != a.Frames || math.Abs(b.Seconds-a.Seconds) > .5/a.FPS+.001 || math.Abs(b.FPS-a.FPS) > max(.005, a.FPS*.001) {
		return nil, fmt.Errorf("输出分辨率、帧数、时长、帧率或音轨校验失败，未交付 %+v", b)
	}
	samples, e := result.sample(n, 512)
	if e != nil {
		return nil, e
	}
	after, _ := summarizeColor(samples)
	if e = os.Link(tmp, dest); e != nil {
		return nil, e
	}
	return M{"media": b, "stats": after}, nil
}
