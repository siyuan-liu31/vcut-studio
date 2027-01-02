package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Construct a local proof from the same frame selections. Delay audio using
// absolute sample offsets so silence and gaps cannot move later cues.
func (s *timelineSpec) localRender(b *otioBundle) (func(string) error, error) {
	idx := map[string]int{}
	args := []string{"-nostdin", "-v", "error", "-n"}
	for i, m := range b.sources {
		args = append(args, "-protocol_whitelist", "file", "-i", m.path)
		idx[m.path] = i
	}
	w, h := s.Width, s.Height
	videoTracks := 0
	for _, tr := range s.Tracks {
		if tr.Kind != "Video" {
			continue
		}
		videoTracks++
		if w == 0 && h == 0 {
			v := obj(b.sources[idx[tr.Clips[0].File]].info["video"])
			width, _ := v["width"].(float64)
			height, _ := v["height"].(float64)
			w, h = int(width), int(height)
		}
	}
	if videoTracks != 1 || w <= 0 || h <= 0 || w%2 != 0 || h%2 != 0 || w > 16384 || h > 16384 {
		return nil, errors.New("本地预览需要一条视频轨和有效的偶数宽高")
	}
	var filters, video, audio []string
	fps := s.FPS
	samples := func(n int64) int64 { return (n*48000 + int64(fps)/2) / int64(fps) }
	gap := func(n int64) {
		if n == 0 {
			return
		}
		id := fmt.Sprintf("[v%d]", len(video))
		filters = append(filters, fmt.Sprintf("color=black:s=%dx%d:r=%d,trim=end_frame=%d,setsar=1%s", w, h, fps, n, id))
		video = append(video, id)
	}
	for _, tr := range s.Tracks {
		var cur int64
		for _, c := range tr.Clips {
			i := idx[c.File]
			cur += c.Gap
			if tr.Kind == "Video" {
				gap(c.Gap)
				id := fmt.Sprintf("[v%d]", len(video))
				filters = append(filters, fmt.Sprintf("[%d:v:0]setpts=PTS-STARTPTS,fps=%d,trim=start_frame=%d:end_frame=%d,setpts=PTS-STARTPTS,scale=%d:%d:force_original_aspect_ratio=decrease,pad=%d:%d:(ow-iw)/2:(oh-ih)/2,setsar=1,format=yuv420p%s", i, fps, c.In, c.In+c.Frames, w, h, w, h, id))
				video = append(video, id)
			}
			if b.sources[i].info["audio"] != nil {
				id := fmt.Sprintf("[a%d]", len(audio))
				filters = append(filters, fmt.Sprintf("[%d:a:0]aresample=48000,atrim=start_sample=%d:end_sample=%d,asetpts=PTS-STARTPTS,adelay=%dS:all=1%s", i, samples(c.In), samples(c.In)+samples(cur+c.Frames)-samples(cur), samples(cur), id))
				audio = append(audio, id)
			}
			cur += c.Frames
		}
		if tr.Kind == "Video" {
			gap(s.frames - cur)
		}
	}
	filters = append(filters, fmt.Sprintf("%sconcat=n=%d:v=1:a=0,setpts=N/(%d*TB)[vout]", strings.Join(video, ""), len(video), fps))
	if len(audio) > 0 {
		filters = append(filters, fmt.Sprintf("%samix=inputs=%d:normalize=0,apad,atrim=end_sample=%d[aout]", strings.Join(audio, ""), len(audio), samples(s.frames)))
	}
	args = append(args, "-filter_complex", strings.Join(filters, ";"), "-map", "[vout]", "-c:v", "libx264", "-crf", "18", "-preset", "veryfast", "-pix_fmt", "yuv420p")
	if len(audio) > 0 {
		args = append(args, "-map", "[aout]", "-c:a", "aac", "-b:a", "192k")
	}
	return func(dest string) error {
		d, e := os.MkdirTemp(filepath.Dir(dest), ".vcut-preview-*")
		if e != nil {
			return e
		}
		defer os.RemoveAll(d)
		p := filepath.Join(d, "proof.mp4")
		if log, err := exec.Command("ffmpeg", append(args, "-movflags", "+faststart", p)...).CombinedOutput(); err != nil {
			return fmt.Errorf("FFmpeg %w %s", err, clipped(string(log)))
		}
		v, e := videoStats(p)
		if e != nil {
			return e
		}
		if v.Width != w || v.Height != h || int64(v.Frames) != s.frames || v.Audio != (len(audio) > 0) || v.FPS != float64(fps) {
			return fmt.Errorf("预览输出与清单不符 %+v", v)
		}
		return os.Link(p, dest)
	}, nil
}
