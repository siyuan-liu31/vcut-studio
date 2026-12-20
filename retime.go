package main

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// Limit memory and accidental render length for short-shot retiming.
const maxRetimeFrames = 250000

type retimeOptions struct {
	speed, curve, frames, motion string
	reverse, draft               bool
}

func (o retimeOptions) active() bool {
	return o.motion != "" || o.speed != "" || o.curve != "" || o.frames != ""
}

type timeAnchor struct {
	frame   int
	seconds float64
}

// Look up real presentation times for fractional source-frame coordinates.
func sourceTimes(input string) ([]float64, error) {
	var r struct {
		Frames []struct {
			Time string `json:"best_effort_timestamp_time"`
		}
	}
	data, e := exec.Command("ffprobe", "-v", "error", "-protocol_whitelist", "file", "-select_streams", "v:0", "-show_entries", "frame=best_effort_timestamp_time", "-of", "json", input).Output()
	if e != nil || json.Unmarshal(data, &r) != nil || len(r.Frames) == 0 {
		return nil, fmt.Errorf("无法读取源帧时间戳")
	}
	times := make([]float64, len(r.Frames))
	var first float64
	for i, f := range r.Frames {
		t, e := strconv.ParseFloat(f.Time, 64)
		if i == 0 {
			first = t
		}
		times[i] = t - first
		if e != nil || !finiteTime(times[i]) || i > 0 && times[i] <= times[i-1] {
			return nil, fmt.Errorf("源帧时间戳异常")
		}
	}
	return times, nil
}
func finiteTime(t float64) bool { return t >= 0 && !math.IsInf(t, 0) }

func readAnchors(path, input string, duration float64) ([]timeAnchor, error) {
	return readTimeMap(path, input, duration, false)
}

func readTimeMap(path, input string, duration float64, reverse bool) ([]timeAnchor, error) {
	st, e := os.Stat(path)
	if e != nil || !st.Mode().IsRegular() || st.Size() > 16<<20 || !strings.EqualFold(filepath.Ext(path), ".csv") {
		return nil, fmt.Errorf("--curve 需要内置曲线名或不超过 16 MiB 的 CSV")
	}
	b, e := os.ReadFile(path)
	if e != nil {
		return nil, e
	}
	reader := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(b, []byte{0xef, 0xbb, 0xbf})))
	reader.FieldsPerRecord = 2
	fields, e := reader.Read()
	if e != nil || fields[0] != "output_frame" || (fields[1] != "source_seconds" && fields[1] != "source_frame") {
		return nil, fmt.Errorf("曲线表头需要 output_frame,source_seconds 或 output_frame,source_frame")
	}
	var times []float64
	if fields[1] == "source_frame" {
		times, e = sourceTimes(input)
		if e != nil {
			return nil, e
		}
	}
	var points []timeAnchor
	for {
		row, e := reader.Read()
		if e == io.EOF {
			break
		}
		if e != nil {
			return nil, e
		}
		i, err := strconv.Atoi(strings.TrimSpace(row[0]))
		t, te := strconv.ParseFloat(strings.TrimSpace(row[1]), 64)
		n := len(points)
		if err != nil || te != nil || !finiteTime(t) || i >= maxRetimeFrames || n == 0 && i != 0 || n > 0 && i <= points[n-1].frame {
			return nil, fmt.Errorf("曲线第 %d 个点无效，成片帧从 0 严格递增，最多 %d 帧", n+1, maxRetimeFrames)
		}
		if times != nil {
			if t > float64(len(times)-1) {
				return nil, fmt.Errorf("成片帧 %d 对应的源帧超出范围", i)
			}
			j := int(t)
			t = times[j] + (t-float64(j))*(times[min(j+1, len(times)-1)]-times[j])
		}
		if t >= duration || n > 0 && t < points[n-1].seconds && !reverse {
			return nil, fmt.Errorf("成片帧 %d 的源时间越界或倒退", i)
		}
		points = append(points, timeAnchor{i, t})
	}
	if len(points) == 0 {
		return nil, fmt.Errorf("曲线至少需要一个点")
	}
	return points, nil
}

// Shape-preserving cubic Hermite interpolation. A flat interval stays flat,
// and every specified output frame samples its exact source time.
func sampleAnchors(p []timeAnchor) []float64 {
	n := len(p)
	if n == 1 {
		return []float64{p[0].seconds}
	}
	h := make([]float64, n-1)
	d := make([]float64, n-1)
	m := make([]float64, n)
	for i := range h {
		h[i] = float64(p[i+1].frame - p[i].frame)
		d[i] = (p[i+1].seconds - p[i].seconds) / h[i]
	}
	m[0], m[n-1] = d[0], d[n-2]
	if n > 2 {
		endpoint := func(a, b int) float64 {
			v := ((2*h[a]+h[b])*d[a] - h[a]*d[b]) / (h[a] + h[b])
			if v*d[a] <= 0 {
				return 0
			}
			return math.Copysign(min(math.Abs(v), 3*math.Abs(d[a])), v)
		}
		m[0], m[n-1] = endpoint(0, 1), endpoint(n-2, n-3)
	}
	for i := 1; i < n-1; i++ {
		if d[i-1]*d[i] > 0 {
			a, b := 2*h[i]+h[i-1], h[i]+2*h[i-1]
			m[i] = (a + b) / (a/d[i-1] + b/d[i])
		}
	}
	out := make([]float64, p[n-1].frame+1)
	for i := range h {
		start, end := p[i], p[i+1]
		out[start.frame] = start.seconds
		for j := start.frame + 1; j < end.frame; j++ {
			x := float64(j-start.frame) / h[i]
			t := start.seconds + x*x*(3-2*x)*(end.seconds-start.seconds) + h[i]*x*(1-x)*((1-x)*m[i]-x*m[i+1])
			if d[i] < 0 {
				out[j] = max(end.seconds, min(out[j-1], t))
			} else {
				out[j] = min(end.seconds, max(out[j-1], t))
			}
		}
	}
	out[len(out)-1] = p[n-1].seconds
	return out
}

func (o retimeOptions) positions(input string, src clipStats, fps float64) (string, []float64, error) {
	if o.speed != "" && (o.frames != "" || o.curve != "") {
		return "", nil, fmt.Errorf("--speed 不能与 --curve 或 --frames 同用")
	}
	if o.curve != "" && !contains("fast-slow slow-fast fast-slow-fast linear", o.curve) {
		if o.frames != "" {
			return "", nil, fmt.Errorf("CSV 尾点决定成片帧数，请省略 --frames")
		}
		points, e := readTimeMap(o.curve, input, src.Seconds, o.reverse)
		if e != nil {
			return "", nil, e
		}
		return "csv", sampleAnchors(points), nil
	}
	mode := first(o.curve, "linear")
	speed := 1.
	if o.speed != "" {
		v, e := strconv.ParseFloat(o.speed, 64)
		if e != nil || !finiteTime(v) || v <= 0 {
			return "", nil, fmt.Errorf("--speed 需要大于 0 的有限倍率")
		}
		speed = v
	}
	count := math.Round(src.Seconds * fps / speed)
	if o.frames != "" {
		v, e := strconv.Atoi(o.frames)
		if e != nil {
			return "", nil, fmt.Errorf("--frames 需要整数")
		}
		count = float64(v)
	}
	if !(count >= 1 && count <= maxRetimeFrames) {
		return "", nil, fmt.Errorf("变速输出需为 1 至 %d 帧", maxRetimeFrames)
	}
	out := make([]float64, int(count))
	duration := src.Seconds
	if mode != "linear" {
		if count < 2 {
			return "", nil, fmt.Errorf("变速曲线至少需要两帧")
		}
		times, e := sourceTimes(input)
		if e != nil {
			return "", nil, e
		}
		duration = times[len(times)-1]
		count-- // Align the last output frame with the last real source image.
	}
	for i := range out {
		x := float64(i) / count
		switch mode {
		case "fast-slow":
			x += .65 * x * (1 - x)
		case "slow-fast":
			x -= .65 * x * (1 - x)
		case "fast-slow-fast":
			x += .65 * x * (1 - x) * (1 - 2*x)
		}
		out[i] = x * duration
		if o.speed != "" {
			out[i] = float64(i) * speed / fps
		}
	}
	return mode, out, nil
}

func writeTimeMap(path string, positions []float64) error {
	var b strings.Builder
	b.WriteString("output_frame,source_seconds\n")
	for i, t := range positions {
		fmt.Fprintf(&b, "%d,%s\n", i, strconv.FormatFloat(t, 'g', -1, 64))
	}
	return os.WriteFile(path, []byte(b.String()), 0600)
}
