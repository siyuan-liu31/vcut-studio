package main

import (
	"bytes"
	binenc "encoding/binary"
	"fmt"
	"io"
	"math"
	"os/exec"
	"sort"
	"strconv"
	"strings"
)

// Detect discontinuous or variable timing before indexing a second video
// stream by frame number. B-frames arrive in decode order.
func (s colorSource) checkCadence() (int, float64, error) {
	data, e := exec.Command("ffprobe", "-v", "error", "-protocol_whitelist", "file", "-select_streams", "v:0", "-show_entries", "packet=pts_time:format=start_time", "-of", "csv", s.path).Output()
	if e != nil {
		return 0, 0, mediaError(e)
	}
	var pts []float64
	start := 0.
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		fields := strings.Split(strings.TrimSpace(line), ",")
		if len(fields) < 2 {
			continue
		}
		t, e := strconv.ParseFloat(fields[1], 64)
		if fields[0] == "format" && e == nil {
			start = t
		}
		if fields[0] == "packet" {
			if e != nil || math.IsInf(t, 0) || math.IsNaN(t) {
				return 0, 0, fmt.Errorf("缺少视频帧时间戳，固定调色可用 --static")
			}
			pts = append(pts, t)
		}
	}
	if len(pts) == 0 {
		return 0, 0, fmt.Errorf("没有可用的视频帧时间戳")
	}
	sort.Float64s(pts)
	for i, t := range pts {
		if math.Abs((t-pts[0])*s.info.FPS-float64(i)) > .22 {
			return 0, 0, fmt.Errorf("动态模式需要恒定帧率，请用恒帧率素材，或用 --static 固定调色")
		}
	}
	return len(pts), pts[0] - start, nil
}

func (s colorSource) analyzeMotion(a adaptiveRecipe) (*adaptivePlan, error) {
	n, delay, e := s.checkCadence()
	if e != nil {
		return nil, e
	}
	obs, e := s.observeFrames(n)
	if e != nil {
		return nil, e
	}
	var shots []visualShot
	if a.Vision != nil {
		shots, e = s.analyzeVision(obs, a.Vision)
		if e != nil {
			return nil, e
		}
	}
	p := planWithVision(obs, s.info.FPS, a, shots)
	p.delay = delay
	return p, nil
}

// Emit one 25³ Hald lookup table per frame. The full-resolution image stays
// in FFmpeg. Consecutive identical tables reuse their encoded pixels.
type haldStream struct {
	grades   []colorGrade
	previous colorGrade
	table    []byte
	offset   int
}

func (h *haldStream) Read(dst []byte) (int, error) {
	if h.offset == len(h.table) {
		if len(h.grades) == 0 {
			return 0, io.EOF
		}
		g := h.grades[0]
		h.grades = h.grades[1:]
		h.offset = 0
		if h.table == nil || h.previous != g {
			const size = 25
			if h.table == nil {
				h.table = make([]byte, size*size*size*6)
			}
			i := 0
			for b := 0; b < size; b++ {
				for green := 0; green < size; green++ {
					for r := 0; r < size; r++ {
						x, y, z := g.pixel(float64(r)/(size-1), float64(green)/(size-1), float64(b)/(size-1))
						for _, v := range [...]float64{x, y, z} {
							binenc.LittleEndian.PutUint16(h.table[i:], uint16(math.Round(v*65535)))
							i += 2
						}
					}
				}
			}
			h.previous = g
		}
	}
	n := copy(dst, h.table[h.offset:])
	h.offset += n
	return n, nil
}

// Select decoded frame numbers explicitly. Time-based resampling can pick
// the neighbouring shot exactly at a cut, especially after a frame-rate change.
func (s colorSource) adaptiveSamples(p *adaptivePlan, n int) ([]colorFrame, error) {
	total := len(p.grades)
	n = min(n, total)
	pick := map[int]bool{}
	if len(p.shots) <= n {
		for j, start := range p.shots {
			end := total
			if j+1 < len(p.shots) {
				end = p.shots[j+1]
			}
			pick[(start+end-1)/2] = true
		}
	}
	// Fill the largest uncovered intervals, including leading/trailing gaps.
	for len(pick) < n {
		left, right, prev := 0, 0, -1
		for j := 0; j <= total; j++ {
			if j == total || pick[j] {
				if j-prev-1 > right-left {
					left, right = prev+1, j
				}
				prev = j
			}
		}
		pick[(left+right)/2] = true
	}
	var ids []int
	for i := range pick {
		ids = append(ids, i)
	}
	sort.Ints(ids)
	var clauses []string
	for _, i := range ids {
		clauses = append(clauses, fmt.Sprintf("eq(n,%d)", i))
	}
	ratio := min(1., 512./float64(max(s.info.Width, s.info.Height)))
	w, h := max(1, int(math.Round(ratio*float64(s.info.Width)))), max(1, int(math.Round(ratio*float64(s.info.Height))))
	vf := "select='" + strings.Join(clauses, "+") + "'," + s.scale(w, h) + ",format=rgb24"
	data, e := exec.Command("ffmpeg", "-v", "error", "-nostdin", "-protocol_whitelist", "file", "-i", s.path, "-map", "0:v:0", "-an", "-sn", "-dn", "-vf", vf, "-fps_mode", "passthrough", "-f", "rawvideo", "-").Output()
	if e != nil {
		return nil, mediaError(e)
	}
	size := w * h * 3
	if len(data) != len(ids)*size {
		return nil, fmt.Errorf("调色预览帧数与取样不符")
	}
	frames := make([]colorFrame, len(ids))
	for j, idx := range ids {
		frames[j] = colorFrame{w, h, (float64(idx) + .5) / p.fps, data[j*size : (j+1)*size]}
	}
	return frames, nil
}

// The reference can be variable-rate. Decode every frame in the chosen
// range and keep only its low-resolution observations, never its audio.
func (s colorSource) observeFrames(n int) ([]colorObservation, error) {
	scale := min(1., 96./float64(max(s.info.Width, s.info.Height)))
	w, h := max(1, int(math.Round(scale*float64(s.info.Width)))), max(1, int(math.Round(scale*float64(s.info.Height))))
	args := []string{"-v", "error", "-nostdin", "-threads", "4", "-filter_threads", "2", "-protocol_whitelist", "file"}
	if s.start > 0 {
		args = append(args, "-ss", fmt.Sprintf("%.9f", s.start))
	}
	args = append(args, "-i", s.path)
	if s.end < s.info.Seconds {
		args = append(args, "-t", fmt.Sprintf("%.9f", s.end-s.start))
	}
	args = append(args, "-map", "0:v:0", "-an", "-sn", "-dn", "-vf", s.scale(w, h)+",format=rgb24", "-fps_mode", "passthrough", "-threads", "1", "-f", "rawvideo", "-")
	cmd := exec.Command("ffmpeg", args...)
	var msg bytes.Buffer
	cmd.Stderr = &msg
	pipe, e := cmd.StdoutPipe()
	if e != nil {
		return nil, e
	}
	if e = cmd.Start(); e != nil {
		return nil, e
	}
	buf := make([]byte, w*h*3)
	var obs []colorObservation
	for {
		if _, e = io.ReadFull(pipe, buf); e != nil {
			break
		}
		obs = append(obs, observeColor(colorFrame{w: w, h: h, rgb: buf}))
	}
	if err := cmd.Wait(); err != nil || e != io.EOF || len(obs) == 0 || (n > 0 && len(obs) != n) {
		return nil, fmt.Errorf("逐帧分析不完整，预期 %d 帧，读取 %d 帧。%s", n, len(obs), msg.String())
	}
	return obs, nil
}
