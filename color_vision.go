package main

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
)

//go:embed color_vision.py
var visionWorker string

type visualFrame struct {
	Embedding []byte    `json:"embedding"`
	Layout    []byte    `json:"layout,omitempty"`
	Person    []float64 `json:"person,omitempty"` // normalised centre, width, height, confidence
}

type visionProfile struct {
	Mode   string        `json:"mode"`
	Rotate string        `json:"rotate,omitempty"`
	Frames []visualFrame `json:"frames"`
}

func (v visionProfile) valid(n int) bool {
	if (v.Mode != "full" && v.Mode != "semantic") || (v.Rotate != "" && v.Rotate != "ccw" && v.Rotate != "cw") || len(v.Frames) != n {
		return false
	}
	for _, f := range v.Frames {
		if len(f.Embedding) != 512 || dotVisual(f.Embedding, f.Embedding) == 0 {
			return false
		}
		if v.Mode == "semantic" {
			if len(f.Layout)+len(f.Person) != 0 {
				return false
			}
			continue
		}
		if len(f.Layout) != 16 {
			return false
		}
		total := 0
		for _, b := range f.Layout {
			total += int(b)
		}
		if total < 119 || total > 135 {
			return false
		}
		if b := f.Person; len(b) > 0 {
			if len(b) != 5 || b[4] < .35 || b[4] > 1 {
				return false
			}
			for k := range 2 {
				if b[k+2] <= 0 || b[k+2] > 1 || b[k]-b[k+2]/2 < -.00002 || b[k]+b[k+2]/2 > 1.00002 {
					return false
				}
			}
		}
	}
	return true
}

func visionHome() string {
	return first(os.Getenv("VCUT_VISION_HOME"), filepath.Join(root(), "vision"))
}
func visionCommand(mode string, w, h int) *exec.Cmd {
	home := visionHome()
	py := filepath.Join(home, ".venv", "bin", "python")
	if !regular(py) {
		py = filepath.Join(home, ".venv", "Scripts", "python.exe")
	}
	return exec.Command(py, "-I", "-B", "-c", visionWorker, home, mode, fmt.Sprint(w), fmt.Sprint(h))
}
func visionCheck() (bool, string) {
	if err := visionCommand("full", 416, 234).Run(); err != nil {
		return false, "请按 docs/color.md 在 " + visionHome() + " 安装视觉环境及 CLIP、YOLOX 权重"
	}
	return true, ""
}

// Split the expression tree so FFmpeg's parser never sees a long sum.
// Keys are sorted, allowing the selected branch to be evaluated lazily.
func selectKeys(ids []int) string {
	if len(ids) == 1 {
		return fmt.Sprintf("eq(n,%d)", ids[0])
	}
	mid := len(ids) / 2
	return fmt.Sprintf("if(lt(n,%d),%s,%s)", ids[mid], selectKeys(ids[:mid]), selectKeys(ids[mid:]))
}

// Stream only the selected frames. No full-resolution frames or persistent cache.
func (s colorSource) visualFeatures(ids []int, mode, rotate string) ([]visualFrame, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	scale := 416. / float64(max(s.info.Width, s.info.Height))
	w, h := max(1, int(math.Round(scale*float64(s.info.Width)))), max(1, int(math.Round(scale*float64(s.info.Height))))
	filter := "select='" + selectKeys(ids) + "'," + s.scale(w, h) + ",format=rgb24"
	if rotate != "" {
		filter += ",transpose=" + map[string]string{"ccw": "cclock", "cw": "clock"}[rotate]
		w, h = h, w
	}
	args := []string{"-nostdin", "-v", "error", "-threads", "4", "-filter_threads", "2", "-protocol_whitelist", "file"}
	if s.start > 0 {
		args = append(args, "-ss", fmt.Sprintf("%.9f", s.start))
	}
	args = append(args, "-i", s.path, "-map", "0:v:0", "-an", "-sn", "-dn")
	if len(filter) > 20000 {
		file, err := os.CreateTemp("", "vcut-select-*")
		if err != nil {
			return nil, err
		}
		defer os.Remove(file.Name())
		_, err = file.WriteString(filter)
		if e := file.Close(); e != nil {
			return nil, e
		}
		if err != nil {
			return nil, err
		}
		args = append(args, visionFilterFileOption(), file.Name())
	} else {
		args = append(args, "-vf", filter)
	}
	args = append(args, "-frames:v", fmt.Sprint(len(ids)), "-fps_mode", "passthrough", "-threads", "1", "-f", "rawvideo", "-")
	ff := exec.Command("ffmpeg", args...)
	var msg bytes.Buffer
	ff.Stderr = &msg
	stream, err := ff.StdoutPipe()
	if err != nil {
		return nil, err
	}
	worker := visionCommand(mode, w, h)
	worker.Stdin = stream
	if err = ff.Start(); err != nil {
		return nil, err
	}
	data, err := worker.Output()
	stream.Close()
	ffErr := ff.Wait()
	if err != nil {
		return nil, fmt.Errorf("视觉分析失败，请检查 vcut deps vision 和 docs/color.md (%v)", mediaError(err))
	}
	if ffErr != nil {
		return nil, fmt.Errorf("视觉抽帧失败 %v %s", ffErr, msg.String())
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	frames := make([]visualFrame, len(ids))
	for i := range frames {
		if err = dec.Decode(&frames[i]); err != nil {
			return nil, fmt.Errorf("视觉抽帧不完整 %d/%d", i, len(ids))
		}
	}
	if !(visionProfile{mode, rotate, frames}).valid(len(ids)) {
		return nil, fmt.Errorf("视觉特征无效")
	}
	return frames, nil
}

func dotVisual(a, b []byte) float64 {
	sum := 0
	for i, x := range a {
		sum += int(int8(x)) * int(int8(b[i]))
	}
	return float64(sum)
}

func visualCost(a, b visualFrame) float64 {
	cos := dotVisual(a.Embedding, b.Embedding) / math.Sqrt(dotVisual(a.Embedding, a.Embedding)*dotVisual(b.Embedding, b.Embedding))
	cost := .55 * (1 - cos)
	// Layout compares the distribution of contrast. A missing detection is
	// unknown, not a negative label. Never force a match to an empty shot.
	for i, v := range a.Layout {
		cost += .12 * math.Abs(float64(v)-float64(b.Layout[i])) / (2 * 127)
	}
	if p, q := a.Person, b.Person; len(p) > 0 && len(q) > 0 {
		dist := math.Hypot(p[0]-q[0], p[1]-q[1]) + .65*math.Abs(math.Sqrt(p[2]*p[3])-math.Sqrt(q[2]*q[3]))
		cost += .13 * math.Min(p[4], q[4]) * bounded(dist-.28, -.28, .52)
	}
	return cost
}

type visualShot struct {
	Keys   []int       `json:"keys"`
	People [][]float64 `json:"people,omitempty"`
	costs  []float64
}

func (s colorSource) analyzeVision(obs []colorObservation, v *visionProfile) ([]visualShot, error) {
	cuts, flash := findColorShots(obs, s.info.FPS)
	shots := make([]visualShot, len(cuts))
	var ids []int
	for i, start := range cuts {
		end := len(obs)
		if i+1 < len(cuts) {
			end = cuts[i+1]
		}
		var clean []int
		for j := start; j < end; j++ {
			f := obs[j].stats
			if !flash[j] && f.Black+f.White < .97 {
				clean = append(clean, j)
			}
		}
		n := min(3, len(clean))
		for j := range n {
			id := clean[(2*j+1)*len(clean)/(2*n)]
			ids = append(ids, id)
			shots[i].Keys = append(shots[i].Keys, id)
		}
	}
	frames, err := s.visualFeatures(ids, v.Mode, "")
	if err != nil {
		return nil, err
	}
	for i := range shots {
		shot := &shots[i]
		shot.costs = make([]float64, len(v.Frames))
		for range shot.Keys {
			f := frames[0]
			frames = frames[1:]
			if v.Mode == "full" {
				shot.People = append(shot.People, f.Person)
			}
			for j, r := range v.Frames {
				shot.costs[j] += visualCost(f, r) / float64(len(shot.Keys))
			}
		}
	}
	return shots, nil
}

// Older FFmpeg versions expose -filter_script. Newer ones load the
// filter argument from a file with the generic slash prefix instead.
func visionFilterFileOption() string {
	help, _ := exec.Command("ffmpeg", "-hide_banner", "-h", "full").CombinedOutput()
	if bytes.Contains(help, []byte("-filter_script")) {
		return "-filter_script:v"
	}
	return "-/filter:v"
}
