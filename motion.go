package main

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

//go:embed motion_worker.py
var motionWorker string

type keyTrack [][]float64
type motionPlan struct {
	Frames                          int
	Time                            keyTrack `json:",omitempty"`
	X                               keyTrack `json:",omitempty"`
	Y                               keyTrack `json:",omitempty"`
	Zoom                            keyTrack `json:",omitempty"`
	Rotation                        keyTrack `json:",omitempty"`
	Track                           string
	Lag, Impact                     int
	Overshoot, Shake, Spin, Shutter float64
	Cuts                            []int
}
type cameraFrame struct{ X, Y, Zoom, Rotation float64 }

func (t keyTrack) validate(n int, lo, hi float64, timeMap bool) error {
	prev := -1.
	for i, k := range t {
		if len(k) != 2 && len(k) != 6 || k[0] < 0 || k[0] != math.Trunc(k[0]) || k[0] <= prev || k[0] >= float64(n) || k[1] < lo || k[1] > hi {
			return fmt.Errorf("第 %d 个关键帧的格式、帧号或数值无效", i+1)
		}
		if len(k) == 6 && (k[2] < 0 || k[2] > 1 || k[4] < 0 || k[4] > 1 || k[3] < 0 || k[3] > 1 || k[5] < 0 || k[5] > 1) {
			return fmt.Errorf("贝塞尔手柄需在 0 到 1 之间")
		}
		prev = k[0]
	}
	if timeMap && (len(t) == 0 || t[0][0] != 0 || prev != float64(n-1)) {
		return fmt.Errorf("时间曲线须覆盖第 0 帧至最后一帧")
	}
	return nil
}

func bezier(t, a, b float64) float64 { return t * (3*(1-t)*((1-t)*a+t*b) + t*t) }

// Handles belong to the departing key. Solve x(u) before evaluating y(u).
func (t keyTrack) sample(n int, fallback float64, lag int) []float64 {
	out := make([]float64, n)
	j := 0
	for i := range out {
		x := float64(i - lag)
		if len(t) == 0 {
			out[i] = fallback
			continue
		}
		for j+1 < len(t) && t[j+1][0] <= x {
			j++
		}
		k := t[j]
		out[i] = k[1]
		if x <= k[0] || j+1 == len(t) {
			continue
		}
		next := t[j+1]
		f := (x - k[0]) / (next[0] - k[0])
		if len(k) == 6 {
			lo, hi := 0., 1.
			for range 32 {
				u := (lo + hi) / 2
				if bezier(u, k[2], k[4]) < f {
					lo = u
				} else {
					hi = u
				}
			}
			f = bezier((lo+hi)/2, k[3], k[5])
		}
		out[i] += f * (next[1] - k[1])
	}
	return out
}

func readMotion(arg string, frames, srcFrames int) (motionPlan, error) {
	p := motionPlan{Frames: frames}
	if timeName, camera, ok := strings.Cut(arg, "+"); ok && contains("microwave pingpong freeze reverse", timeName) && contains("punch spin push pull whip push-pull", camera) {
		timing, err := readMotion(timeName, frames, srcFrames)
		if err != nil {
			return p, err
		}
		p, err = readMotion(camera, frames, srcFrames)
		p.Time = timing.Time
		return p, err
	}
	switch arg {
	case "microwave", "pingpong", "freeze", "reverse", "punch", "spin", "push", "pull", "whip", "push-pull":
		if frames < 5 || frames > maxRetimeFrames || srcFrames < 2 {
			return p, fmt.Errorf("动效预设至少需要 5 个成片帧和 2 个源帧")
		}
		n, m := float64(frames-1), float64(srcFrames-1)
		a, b := math.Round(n*.375), math.Round(n*.625)
		if a == b {
			b++
		}
		p.Impact = int(a)
		switch arg {
		case "microwave", "freeze":
			peak, back := m*38/58, m*24/58
			if arg == "freeze" {
				back = peak
			}
			p.Time = keyTrack{{0, 0, .23, 0, .62, 1}, {a, peak, .42, 0, .58, 1}, {b, back, .33, 0, .74, 1}, {n, m}}
		case "pingpong":
			p.Time = keyTrack{{0, 0, .33, 0, .67, 1}, {math.Round(n / 3), m, .33, 0, .67, 1}, {math.Round(2 * n / 3), 0, .33, 0, .67, 1}, {n, m}}
		case "reverse":
			p.Time = keyTrack{{0, m}, {n, 0}}
		case "push", "pull", "whip", "push-pull":
			p.Shutter = 180
			p.Track = "auto"
			p.Lag = min(frames/10, 3)
			end := n - float64(p.Lag)
			switch arg {
			case "push":
				p.Zoom = keyTrack{{0, 1, .17, .84, .34, 1}, {end, 1.34}}
			case "pull":
				p.Zoom = keyTrack{{0, 1.46, .57, 0, .18, 1}, {end, 1}}
			case "whip":
				p.Track = "none"
				p.Lag = 0
				p.Zoom = keyTrack{{0, 1.34}}
				p.X = keyTrack{{0, -.115, .78, .02, .22, .98}, {n, .115}}
				p.Rotation = keyTrack{{0, -3, .7, 0, .32, 1}, {n, 3}}
			case "push-pull":
				p.Zoom = keyTrack{{0, 1, .18, .7, .31, 1}, {a, 1.36, .64, 0, .23, 1}, {end, 1.02}}
			}
		case "punch":
			p.Track = "auto"
			p.Lag = min(3, frames/8)
			p.Zoom = keyTrack{{0, 1, .27, 0, .51, 1}, {a, 1.18}}
			p.Overshoot = .034
			p.Shake = .012
			p.Shutter = 160
		case "spin":
			p.Impact = frames / 2
			p.Spin = 12
			p.Shutter = 200
		}
	default:
		st, e := os.Stat(arg)
		if e != nil || !st.Mode().IsRegular() || st.Size() > 16<<20 || !strings.EqualFold(filepath.Ext(arg), ".json") {
			return p, fmt.Errorf("需要动效预设或不超过 16 MiB 的 JSON")
		}
		data, e := os.ReadFile(arg)
		if e != nil {
			return p, e
		}
		if containsNullJSON(data) {
			return p, fmt.Errorf("动效参数不能为 null")
		}
		dec := json.NewDecoder(bytes.NewReader(data))
		dec.DisallowUnknownFields()
		var obj *motionPlan
		if e = dec.Decode(&obj); e != nil {
			return p, e
		}
		if obj == nil || dec.Decode(new(any)) != io.EOF {
			return p, fmt.Errorf("需要单一动效对象")
		}
		p = *obj
		if p.Frames == 0 {
			p.Frames = frames
		}
	}
	n := p.Frames
	if n < 1 || n > maxRetimeFrames || p.Lag < 0 || p.Lag >= n || p.Impact < 0 || p.Impact >= n ||
		p.Overshoot < 0 || p.Overshoot > .3 || p.Shake < 0 || p.Shake > .1 || math.Abs(p.Spin) > 90 || p.Shutter < 0 || p.Shutter > 360 ||
		p.Track != "" && !contains("auto none face eye subject", p.Track) {
		return p, fmt.Errorf("动效参数越界，见 vcut help motion")
	}
	for i, c := range p.Cuts {
		if c <= 0 || c >= srcFrames || i > 0 && c <= p.Cuts[i-1] {
			return p, fmt.Errorf("cuts 需要递增的镜头起始源帧")
		}
	}
	for _, a := range []struct {
		name   string
		t      keyTrack
		lo, hi float64
	}{
		{"time", p.Time, 0, float64(srcFrames - 1)}, {"x", p.X, -1, 1}, {"y", p.Y, -1, 1}, {"zoom", p.Zoom, 1, 8}, {"rotation", p.Rotation, -360, 360},
	} {
		if a.name == "time" && a.t == nil {
			continue
		}
		if err := a.t.validate(n, a.lo, a.hi, a.name == "time"); err != nil {
			return p, fmt.Errorf("%s: %w", a.name, err)
		}
	}
	return p, nil
}

func (p motionPlan) camera() []cameraFrame {
	out := make([]cameraFrame, p.Frames)
	x, y := p.X.sample(p.Frames, 0, p.Lag), p.Y.sample(p.Frames, 0, p.Lag)
	z, r := p.Zoom.sample(p.Frames, 1, p.Lag), p.Rotation.sample(p.Frames, 0, p.Lag)
	for i := range out {
		out[i] = cameraFrame{x[i], y[i], z[i], r[i]}
	}
	return out
}

func motionHome() string {
	return first(os.Getenv("VCUT_MOTION_HOME"), filepath.Join(root(), "motion"))
}

func motionAnalyze(a []string) int {
	if len(a) == 0 {
		return help([]string{"motion"})
	}
	if len(a) < 2 || a[0] != "analyze" {
		return problem(2, "E_USAGE", fmt.Errorf("见 vcut help motion"))
	}
	f := flag.NewFlagSet("motion", flag.ContinueOnError)
	f.SetOutput(io.Discard)
	rotate := f.String("rotate", "none", "")
	out := f.String("output", "", "")
	run := f.Bool("run", false, "")
	input, e := filepath.Abs(a[1])
	if e != nil || !regular(input) || f.Parse(a[2:]) != nil || f.NArg() != 0 || !contains("none ccw cw", *rotate) || !strings.EqualFold(filepath.Ext(*out), ".json") {
		return problem(2, "E_USAGE", fmt.Errorf("见 vcut help motion"))
	}
	if _, err := os.Lstat(*out); !os.IsNotExist(err) {
		return problem(2, "E_EXISTS", fmt.Errorf("目标存在或不可访问"))
	}
	if code := require("media"); code != 0 {
		return code
	}
	info, err := videoStats(input)
	if err != nil {
		return problem(11, "E_MEDIA", err)
	}
	if info.Frames > 18000 || info.Seconds*info.FPS > 18001 {
		return problem(2, "E_USAGE", fmt.Errorf("参考段最多 18000 帧"))
	}
	if ok, hint := animeCheck("resize"); !ok {
		return problem(9, "E_DEP", fmt.Errorf("%s", hint))
	}
	report := M{"input": info, "output": *out, "rotate": *rotate, "sent": false, "state": "dry_run"}
	if !*run {
		return emit(report, 0)
	}
	cmd := exec.Command(animePython(), "-I", "-B", "-c", motionWorker, input, *rotate, fmt.Sprint(info.FPS))
	data, err := cmd.Output()
	if err != nil {
		return problem(11, "E_MEDIA", fmt.Errorf("参考分析失败，请检查解码与帧数限制: %w", err))
	}
	var summary struct {
		Frames int
		Shots  []json.RawMessage
		Cuts   []int
	}
	if json.Unmarshal(data, &summary) != nil || len(summary.Shots) == 0 || info.Frames > 0 && info.Frames != summary.Frames {
		return problem(11, "E_MEDIA", fmt.Errorf("参考分析帧数或结果不符"))
	}
	tmp, err := os.CreateTemp(filepath.Dir(*out), ".vcut-motion-")
	if err != nil {
		return problem(6, "E_FILE", err)
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(data)
	if e := tmp.Close(); err == nil {
		err = e
	}
	if err == nil {
		err = os.Link(tmp.Name(), *out)
	}
	if err != nil {
		return problem(6, "E_FILE", err)
	}
	report["state"] = "completed"
	report["shots"] = len(summary.Shots)
	report["cuts"] = summary.Cuts
	return emit(report, 0)
}
