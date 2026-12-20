package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

//go:embed anime_worker.py
var animeWorker string

type animeConfig struct {
	Curve                                              string `json:",omitempty"`
	positions                                          []float64
	Motion                                             *motionPlan `json:",omitempty"`
	Bidirectional, Draft                               bool
	motionData                                         []byte
	Operation                                          string
	Style                                              string
	Strength                                           int
	FPS                                                string
	Width, Height, ContentWidth, ContentHeight, Frames int
	Stages                                             []string
}

func animeHome() string {
	return first(os.Getenv("VCUT_ANIME_HOME"), filepath.Join(root(), "anime"))
}
func animePython() string {
	if path := os.Getenv("VCUT_ANIME_PYTHON"); path != "" {
		return path
	}
	for _, path := range []string{filepath.Join(animeHome(), ".venv", "bin", "python"), filepath.Join(animeHome(), ".venv", "Scripts", "python.exe")} {
		if path != "" && filepath.IsAbs(path) && regular(path) {
			return path
		}
	}
	return "python3"
}
func animeCmd(args ...string) *exec.Cmd {
	return exec.Command(animePython(), append([]string{"-I", "-B", "-c", animeWorker, animeHome()}, args...)...)
}

func animeCheck(op string) (bool, string) {
	if p := os.Getenv("VCUT_ANIME_PYTHON"); p != "" && (!filepath.IsAbs(p) || !regular(p)) {
		return false, "VCUT_ANIME_PYTHON 需要指向本地解释器的绝对路径"
	}
	if !filepath.IsAbs(animeHome()) {
		return false, "VCUT_ANIME_HOME 需要绝对路径"
	}
	if !regular(filepath.Join(animeHome(), "anime.pth")) && op != "interpolate" && op != "resize" {
		return false, "在 VCUT_ANIME_HOME 中准备 AnimeVideo V3 的 anime.pth，见 docs/anime.md"
	}
	if !regular(filepath.Join(animeHome(), "r426", "flownet.pkl")) && op != "upscale" && op != "resize" {
		return false, "在 VCUT_ANIME_HOME 中准备 r426/flownet.pkl 和 RIFE 4.26 网络定义"
	}
	msg, err := animeCmd("check", op).CombinedOutput()
	if err != nil {
		return false, "检查 VCUT_ANIME_PYTHON 及 VCUT_ANIME_HOME: " + first(strings.TrimSpace(string(msg)), err.Error())
	}
	return true, ""
}

// Check the models actually used. A high-frame-rate input can bypass interpolation.
func (c animeConfig) dependencies() string {
	vfi, sr := slices.Contains(c.Stages, "RIFE 4.26"), slices.Contains(c.Stages, "AnimeVideo V3")
	switch {
	case vfi && sr:
		return "enhance"
	case vfi:
		return "interpolate"
	case sr:
		return "upscale"
	default:
		return "resize"
	}
}

var animeRate = regexp.MustCompile(`^[0-9]+([.][0-9]+|/[1-9][0-9]*)?$`)

func planAnime(op, style, strength, fps string, src clipStats) (animeConfig, error) {
	return planAnimeWithTiming(op, style, strength, fps, src, retimeOptions{}, "")
}
func planAnimeWithTiming(op, style, strength, fps string, src clipStats, o retimeOptions, input string) (animeConfig, error) {
	c := animeConfig{Operation: op, Style: style, Strength: 70, Width: src.Width, Height: src.Height}
	if !contains("2d 3d unknown", style) {
		return c, fmt.Errorf("--style 需要 2d、3d 或 unknown")
	}
	if style == "2d" {
		c.Strength = 100
	}
	if strength != "" {
		v, err := strconv.Atoi(strength)
		if err != nil || v < 0 || v > 100 {
			return c, fmt.Errorf("--strength 需要 0 至 100 的整数")
		}
		c.Strength = v
	}
	if src.Width%2 != 0 || src.Height%2 != 0 {
		return c, fmt.Errorf("输入宽高需为偶数")
	}
	if fps == "" {
		fps = strconv.FormatFloat(src.FPS, 'f', 9, 64)
		if op != "upscale" && src.FPS < 59.939 {
			fps = "60"
			for _, r := range []float64{24000.0 / 1001, 30000.0 / 1001} {
				if math.Abs(src.FPS-r) < .001 {
					fps = "60000/1001"
				}
			}
		}
	}
	if len(fps) > 32 || !animeRate.MatchString(fps) {
		return c, fmt.Errorf("--fps 需要十进制帧率或正整数分数")
	}
	target := rate(fps)
	if math.IsNaN(target) || math.IsInf(target, 0) || target <= 0 || target > 240 {
		return c, fmt.Errorf("目标帧率需要大于 0 且不超过 240 fps")
	}
	if o.reverse && o.curve == "" || o.draft && (!o.active() || op != "interpolate") {
		return c, fmt.Errorf("--bidirectional 需要 CSV，--draft 需要 interpolate 和曲线或动效")
	}
	if !o.active() && target+0.000001 < src.FPS {
		return c, fmt.Errorf("未变速时目标帧率不能低于源帧率")
	}
	c.FPS = fps
	c.Frames = int(math.Round(src.Seconds * target))
	if o.active() {
		if op != "interpolate" && op != "enhance" {
			return c, fmt.Errorf("变速仅支持 interpolate 或 enhance")
		}
		c.Draft = o.draft
		var mode string
		var times []float64
		var e error
		if o.speed != "" || o.curve != "" || o.frames != "" {
			mode, times, e = o.positions(input, src, target)
			if e != nil {
				return c, e
			}
			if o.reverse && mode != "csv" {
				return c, fmt.Errorf("--bidirectional 仅用于 CSV")
			}
		}
		if o.motion != "" {
			pts, err := sourceTimes(input)
			if err != nil {
				return c, err
			}
			n := c.Frames
			if times != nil {
				n = len(times)
			}
			p, err := readMotion(o.motion, n, len(pts))
			if err != nil {
				return c, err
			}
			if len(p.Time) > 0 && (o.speed != "" || o.curve != "") || times != nil && p.Frames != n {
				return c, fmt.Errorf("动效时间曲线或帧数冲突")
			}
			if len(p.Time) > 0 {
				mode = "motion"
				times = p.Time.sample(p.Frames, 0, 0)
				for i, t := range times {
					j := int(t)
					times[i] = pts[j] + (t-float64(j))*(pts[min(j+1, len(pts)-1)]-pts[j])
				}
			} else if times == nil {
				mode = "linear"
				times = make([]float64, p.Frames)
				for i := range times {
					times[i] = float64(i) * src.Seconds / float64(p.Frames)
				}
			}
			c.motionData, err = json.Marshal(struct {
				Plan   motionPlan
				Camera []cameraFrame
				Home   string
			}{p, p.camera(), motionHome()})
			if err != nil {
				return c, err
			}
			p.Time = nil
			p.Zoom = nil
			p.X = nil
			p.Y = nil
			p.Rotation = nil
			p.Cuts = nil
			c.Motion = &p
		}
		c.Bidirectional = !slices.IsSorted(times)
		c.Curve, c.positions, c.Frames = mode, times, len(times)
	}
	if c.Frames < 1 {
		return c, fmt.Errorf("选段过短")
	}
	if o.active() || target > src.FPS+0.000001 && op != "upscale" && op != "resize" {
		if c.Draft {
			c.Stages = append(c.Stages, "nearest")
		} else {
			c.Stages = append(c.Stages, "RIFE 4.26")
		}
	} else if op == "interpolate" {
		return c, fmt.Errorf("仅补帧时目标帧率必须高于输入")
	}
	if op != "interpolate" {
		c.Width, c.Height = 3840, 2160
		if src.Height > src.Width {
			c.Width, c.Height = c.Height, c.Width
		}
	}
	scale := math.Min(float64(c.Width)/float64(src.Width), float64(c.Height)/float64(src.Height))
	even := func(n int) int { return max(2, int(math.Round(float64(n)*scale/2))*2) }
	c.ContentWidth, c.ContentHeight = even(src.Width), even(src.Height)
	if scale > 1 && c.Strength > 0 {
		c.Stages = append(c.Stages, "AnimeVideo V3")
		if scale > 4 {
			c.Stages = append(c.Stages, "Lanczos to UHD")
		}
	} else if scale != 1 {
		c.Stages = append(c.Stages, "Lanczos")
	}
	if c.Motion != nil && (c.Motion.Track == "eye" || c.Motion.Track == "face") && !regular(filepath.Join(motionHome(), "yunet.onnx")) {
		return c, fmt.Errorf("缺少人脸与眼睛跟踪模型 yunet.onnx，见 docs/motion.md")
	}
	if c.Motion != nil {
		c.Stages = append(c.Stages, "camera")
	}
	if c.ContentWidth != c.Width || c.ContentHeight != c.Height {
		c.Stages = append(c.Stages, "center pad")
	}
	return c, nil
}

func runAnime(c animeConfig, info clipStats, input, dest string, run, keep bool) int {
	report := M{"operation": c.Operation, "engine": "anime", "plan": c, "input": info, "output": dest, "silent": true, "sent": false}
	var sidecar string
	if c.Curve != "" {
		sidecar = dest + ".curve.csv"
		if _, err := os.Lstat(sidecar); !os.IsNotExist(err) {
			return problem(2, "E_EXISTS", fmt.Errorf("逐帧映射表已存在或不可访问，未覆盖"))
		}
		report["curveFile"] = sidecar
		report["outputSeconds"] = float64(c.Frames) / rate(c.FPS)
		report["sourceFirst"] = c.positions[0]
		report["sourceLast"] = c.positions[c.Frames-1]
		if c.Curve == "linear" && c.Frames > 1 {
			report["speed"] = c.positions[1] * rate(c.FPS)
		}
	}
	if !run {
		report["state"] = "dry_run"
		return emit(report, 0)
	}
	work, err := os.MkdirTemp(filepath.Dir(dest), ".vcut-enhance-")
	if err != nil {
		return problem(11, "E_MEDIA", err)
	}
	fail := func(code int, name string, err error) int {
		report["work"], report["message"], report["code"] = work, err.Error(), name
		return emit(report, code)
	}
	mapPath := filepath.Join(work, "curve.csv")
	if sidecar != "" {
		if err = writeTimeMap(mapPath, c.positions); err != nil {
			return fail(6, "E_FILE", err)
		}
	}
	if c.Motion != nil || c.Bidirectional || c.Draft || (c.Style == "2d" && slices.Contains(c.Stages, "RIFE 4.26")) {
		if err = os.WriteFile(filepath.Join(work, "motion_worker.py"), []byte(motionWorker), 0600); err != nil {
			return fail(6, "E_FILE", err)
		}
		if c.Motion != nil {
			if err = os.WriteFile(filepath.Join(work, "motion.json"), c.motionData, 0600); err != nil {
				return fail(6, "E_FILE", err)
			}
		}
	}
	data, err := json.Marshal(c)
	if err != nil {
		return fail(2, "E_USAGE", err)
	}
	path := filepath.Join(work, "anime.mp4")
	start := time.Now()
	if err = engineProcess(animeCmd("render", string(data), input, path), filepath.Join(work, "anime.log")); err != nil {
		if c.Motion != nil || c.Bidirectional || c.Draft {
			log, _ := os.ReadFile(filepath.Join(work, "anime.log"))
			for key, msg := range map[string]string{"Reverse motion crosses a cut": "倒放跨越切点，请先按单镜裁切", "Install pinned yunet.onnx": "人脸检测模型不存在或校验失败", "Replay exceeds": "回放缓存超过 8 GiB，请缩短选段"} {
				if strings.Contains(string(log), key) {
					return fail(11, "E_MEDIA", fmt.Errorf("%s", msg))
				}
			}
		}
		return fail(11, "E_MEDIA", fmt.Errorf("本地动漫处理失败，见 anime.log: %w", err))
	}
	report["elapsedSeconds"] = time.Since(start).Seconds()
	metrics, err := os.ReadFile(filepath.Join(work, "metrics.json"))
	var stats M
	if err != nil || json.Unmarshal(metrics, &stats) != nil || stats == nil {
		return fail(6, "E_FILE", fmt.Errorf("缺少有效计时数据"))
	}
	report["metrics"] = stats
	result, err := videoStats(path)
	if err == nil {
		duration := info.Seconds
		if sidecar != "" {
			duration = float64(c.Frames) / rate(c.FPS)
		}
		err = result.verify(c.Width, c.Height, rate(c.FPS), duration)
		if err == nil && sidecar != "" && math.Abs(result.Seconds-duration) > 0.000002 {
			err = fmt.Errorf("变速成片时长与帧数不符，实测 %.9f，预期 %.9f", result.Seconds, duration)
		}
	}
	if err != nil {
		return fail(6, "E_FILE", err)
	}
	if sidecar != "" {
		if err = os.Link(mapPath, sidecar); err != nil {
			return fail(6, "E_FILE", err)
		}
	}
	if err = os.Link(path, dest); err != nil {
		if sidecar != "" {
			a, ea := os.Lstat(sidecar)
			b, eb := os.Lstat(mapPath)
			if ea == nil && eb == nil && os.SameFile(a, b) {
				os.Remove(sidecar)
			}
		}
		return fail(6, "E_FILE", err)
	}
	report["result"] = result
	if keep || os.RemoveAll(work) != nil {
		report["work"] = work
	}
	return emit(report, 0)
}
