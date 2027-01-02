package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

func probe(path string) (M, error) { return probeDetails(path, false) }

func probeDetails(path string, streamTimes bool) (M, error) {
	b, e := exec.Command("ffprobe", "-v", "error", "-protocol_whitelist", "file", "-show_entries", "format=duration,size:stream=codec_type,codec_name,width,height,avg_frame_rate,duration", "-of", "json", path).Output()
	if e != nil {
		return nil, fmt.Errorf("ffprobe 无法读取文件 %w", e)
	}
	var r M
	if e = json.Unmarshal(b, &r); e != nil {
		return nil, e
	}
	info := pick(obj(r["format"]), "duration", "size")
	for _, v := range asList(r["streams"]) {
		s := obj(v)
		k := str(s["codec_type"])
		if streamTimes && (k == "audio" || k == "video") && info[k] == nil {
			info[k+"Duration"] = s["duration"]
		}
		if k == "video" && info[k] == nil {
			info[k] = pick(s, "width", "height", "codec_name", "avg_frame_rate")
		}
		if k == "audio" && info[k] == nil {
			info[k] = s["codec_name"]
		}
	}
	return info, nil
}
func seconds(s string) (float64, error) {
	x, e := strconv.ParseFloat(s, 64)
	if e != nil || math.IsNaN(x) || math.IsInf(x, 0) || x < 0 {
		return 0, fmt.Errorf("需要非负秒数 %q", s)
	}
	return x, nil
}
func cutGraph(spec string, duration float64, audio bool) (string, float64, error) {
	chunks := strings.Split(spec, ",")
	var filters, links strings.Builder
	total := 0.0
	for i, c := range chunks {
		l, r, ok := strings.Cut(c, ":")
		a, e := seconds(l)
		b, f := seconds(r)
		if !ok || e != nil || f != nil || a >= b || b > duration+1e-6 {
			return "", 0, fmt.Errorf("无效片段 %q，源时长 %.6f 秒", c, duration)
		}
		total += b - a
		fmt.Fprintf(&filters, "[0:v:0]trim=start=%.9f:end=%.9f,setpts=PTS-STARTPTS[v%d];", a, b, i)
		fmt.Fprintf(&links, "[v%d]", i)
		if audio {
			fmt.Fprintf(&filters, "[0:a:0]atrim=start=%.9f:end=%.9f,asetpts=PTS-STARTPTS[a%d];", a, b, i)
			fmt.Fprintf(&links, "[a%d]", i)
		}
	}
	suffix := "0[v]"
	if audio {
		suffix = "1[v][a]"
	}
	return fmt.Sprintf("%s%sconcat=n=%d:v=1:a=%s", filters.String(), links.String(), len(chunks), suffix), total, nil
}
func media(a []string) int {
	if len(a) == 0 || a[len(a)-1] == "--help" {
		return help([]string{"media"})
	}
	op := a[0]
	if !(op == "probe" && len(a) == 2 || contains("cut frame", op) && len(a) == 4) {
		return problem(2, "E_USAGE", fmt.Errorf("参见 vcut help media"))
	}
	feature := "media"
	if op == "probe" {
		feature = "probe"
	}
	if c := require(feature); c != 0 {
		return c
	}
	input, e := filepath.Abs(a[1])
	if e != nil || !regular(input) {
		return problem(2, "E_USAGE", fmt.Errorf("需要本地媒体文件"))
	}
	info, e := probe(input)
	if e != nil {
		return problem(11, "E_MEDIA", e)
	}
	if op == "probe" {
		return emit(info, 0)
	}
	duration, e := seconds(str(info["duration"]))
	if e != nil || duration <= 0 || info["video"] == nil {
		return problem(11, "E_MEDIA", fmt.Errorf("需要有时长的视频"))
	}
	dest, e := filepath.Abs(a[3])
	if e != nil {
		return problem(2, "E_USAGE", e)
	}
	if _, e = os.Lstat(dest); !os.IsNotExist(e) {
		return problem(2, "E_EXISTS", fmt.Errorf("目标存在或不可访问，未覆盖"))
	}
	args := []string{"-nostdin", "-v", "error", "-n", "-protocol_whitelist", "file", "-i", input}
	ext := strings.ToLower(filepath.Ext(dest))
	expected := 0.0
	if op == "frame" {
		t, err := seconds(a[2])
		if err != nil || t >= duration || !contains(".png .jpg .jpeg", ext) {
			return problem(2, "E_USAGE", fmt.Errorf("检查截帧秒数和图片后缀"))
		}
		args = append(args, "-ss", fmt.Sprintf("%.9f", t), "-frames:v", "1", "-update", "1")
	} else {
		if ext != ".mp4" {
			return problem(2, "E_USAGE", fmt.Errorf("剪辑输出应为 .mp4"))
		}
		graph, total, err := cutGraph(a[2], duration, info["audio"] != nil)
		if err != nil {
			return problem(2, "E_USAGE", err)
		}
		expected = total
		args = append(args, "-filter_complex", graph, "-map", "[v]", "-c:v", "libx264", "-crf", "18", "-pix_fmt", "yuv420p", "-movflags", "+faststart")
		if info["audio"] != nil {
			args = append(args, "-map", "[a]", "-c:a", "aac", "-b:a", "192k")
		}
	}
	dir, e := os.MkdirTemp(filepath.Dir(dest), ".vcut-")
	if e != nil {
		return problem(11, "E_MEDIA", e)
	}
	defer os.RemoveAll(dir)
	tmp := filepath.Join(dir, "output"+ext)
	b, e := exec.Command("ffmpeg", append(args, tmp)...).CombinedOutput()
	if e != nil || !regular(tmp) {
		return problem(11, "E_MEDIA", fmt.Errorf("未生成文件 %s", clipped(string(b))))
	}
	result, err := probe(tmp)
	if err != nil || result["video"] == nil {
		return problem(11, "E_MEDIA", fmt.Errorf("产物校验失败"))
	}
	if op == "cut" {
		got, err := seconds(str(result["duration"]))
		if err != nil || math.Abs(got-expected) > 0.15 || (info["audio"] == nil) != (result["audio"] == nil) {
			return problem(11, "E_MEDIA", fmt.Errorf("产物时长或音轨不符合预期"))
		}
	}
	if err = os.Link(tmp, dest); err != nil {
		return problem(11, "E_MEDIA", err)
	}
	result["output"] = dest
	return emit(result, 0)
}
