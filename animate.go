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
	"runtime"
	"strings"
)

//go:embed animate_worker.py
var animateWorker string

//go:embed animate_video.py
var animateVideo string

//go:embed animate_player.js
var animatePlayer string

func animateHome() string {
	return first(os.Getenv("VCUT_MADO_HOME"), filepath.Join(root(), "mado"))
}

func animatePython() string {
	if runtime.GOOS == "windows" {
		return filepath.Join(animateHome(), ".venv", "Scripts", "python.exe")
	}
	return filepath.Join(animateHome(), ".venv", "bin", "python")
}

func animateProcess(config M) (M, error) {
	config["home"] = animateHome()
	data, err := json.Marshal(config)
	if err != nil {
		return nil, err
	}
	worker := animateWorker
	if obj(config["plan"])["source"] == "webp" {
		worker = animateVideo
	}
	cmd := exec.Command(animatePython(), "-I", "-B", "-X", "utf8", "-c", worker)
	cmd.Stdin = bytes.NewReader(data)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	buf, err := cmd.Output()
	if err != nil {
		detail := strings.TrimSpace(stderr.String())
		if len(detail) > 800 {
			detail = detail[:800]
		}
		return nil, fmt.Errorf("MADO %w %s", err, detail)
	}
	var reply M
	if err = json.Unmarshal(buf, &reply); err != nil {
		return nil, err
	}
	return reply, nil
}

func animateCheck() (bool, string) {
	const hint = "请检查 VCUT_MADO_HOME 下的 .venv、weights 和 Chromium，见 docs/animate.md"
	if !filepath.IsAbs(animateHome()) || !regular(animatePython()) {
		return false, hint
	}
	result, err := animateProcess(M{"check": true})
	if err != nil {
		return false, fmt.Sprintf("%s。%v", hint, err)
	}
	return result["ready"] == true, hint
}

func animatePlan(args []string) (M, bool, error) {
	usage := fmt.Errorf("用法 vcut animate 图片 输出.mp4 [选项] [--run]，见 vcut help animate")
	if len(args) < 2 || strings.HasPrefix(args[0], "-") {
		return nil, false, usage
	}
	input, err := filepath.Abs(args[0])
	if err != nil {
		return nil, false, err
	}
	st, err := os.Stat(input)
	if err != nil || !st.Mode().IsRegular() || st.Size() < 1 || st.Size() > 512<<20 || !contains(".png .jpg .jpeg .webp", strings.ToLower(filepath.Ext(input))) {
		return nil, false, fmt.Errorf("请提供 PNG、JPEG 或 WebP 文件，最大 512 MiB")
	}
	f := flag.NewFlagSet("animate", flag.ContinueOnError)
	f.SetOutput(io.Discard)
	var dest string
	tail := args[1:]
	if !strings.HasPrefix(tail[0], "-") {
		dest = tail[0]
		tail = tail[1:]
	}
	f.Func("output", "", func(path string) error {
		if dest != "" || path == "" {
			return fmt.Errorf("请指定一个输出路径")
		}
		dest = path
		return nil
	})
	run := f.Bool("run", false, "")
	convert := f.Bool("from-webp", false, "")
	bg := f.String("background", "green", "")
	fps := f.Int("fps", 20, "")
	seconds := f.Int("seconds", 5, "")
	lossless := f.Bool("lossless", false, "")
	effect := f.String("effect", "none", "")
	choke := f.Float64("choke", 0, "")
	soft := f.Int("soft", 20, "")
	controls := map[string]*int{}
	for key, value := range map[string]int{"blink": 14, "gaze": 64, "sway": 46, "breath": 60, "hair": 48, "talk": 0} {
		controls[key] = f.Int(key, value, "")
	}
	if err := f.Parse(tail); err != nil {
		return nil, false, err
	}
	if f.NArg() != 0 || dest == "" || !contains("green original city", *bg) || !contains("none fireflies rain", *effect) || (*bg == "green" && *effect != "none") || *fps < 2 || *fps > 60 || *seconds < 1 || *seconds > 30 || math.IsNaN(*choke) || *choke < -2 || *choke > 3 || *soft < 0 || *soft > 100 {
		return nil, false, usage
	}
	used := map[string]bool{}
	f.Visit(func(opt *flag.Flag) { used[opt.Name] = true })
	if *bg != "green" && (used["choke"] || used["soft"]) {
		return nil, false, usage
	}
	if strings.HasPrefix(dest, "-") {
		return nil, false, usage
	}
	out, err := filepath.Abs(dest)
	if err != nil {
		return nil, false, err
	}
	ext := strings.ToLower(filepath.Ext(out))
	if ext != ".mp4" {
		return nil, false, usage
	}
	if *convert {
		if !strings.EqualFold(filepath.Ext(input), ".webp") {
			return nil, false, usage
		}
		for opt := range used {
			if !contains("from-webp run output lossless", opt) {
				return nil, false, fmt.Errorf("转为视频时保留已有动作，不接受 --%s", opt)
			}
		}
		return M{"state": "dry_run", "sent": false, "source": "webp", "lossless": *lossless, "input": input, "output": out, "format": "mp4"}, *run, nil
	}
	if st.Size() > 20<<20 {
		return nil, false, fmt.Errorf("静态图上限为 20 MiB，已有动图转 MP4 请用 --from-webp")
	}
	motion := M{}
	for key, n := range controls {
		if *n < 0 || *n > 100 || key == "blink" && *n > 30 {
			return nil, false, fmt.Errorf("--%s 超出范围，见 vcut help animate", key)
		}
		motion[key] = *n
	}
	plan := M{"state": "dry_run", "sent": false, "engine": "mado", "input": input, "output": out, "background": *bg, "format": ext[1:], "fps": *fps, "seconds": *seconds, "frames": *seconds * *fps, "lossless": *lossless, "effect": *effect, "motion": motion}
	if *bg == "green" {
		plan["keyColor"] = "#00FF00"
		plan["choke"] = *choke
		plan["soft"] = *soft
	}
	return plan, *run, nil
}

func animate(args []string) int {
	if len(args) == 0 || contains("-h --help", args[0]) || contains("-h --help", args[len(args)-1]) {
		return help([]string{"animate"})
	}
	plan, run, err := animatePlan(args)
	if err != nil {
		return problem(2, "E_USAGE", err)
	}
	out := str(plan["output"])
	if _, err = os.Lstat(out); err == nil {
		return problem(6, "E_EXISTS", fmt.Errorf("请指定未使用的输出文件 %s", out))
	} else if !os.IsNotExist(err) {
		return problem(6, "E_FILE", err)
	}
	if parent, err := os.Stat(filepath.Dir(out)); err != nil || !parent.IsDir() {
		return problem(6, "E_FILE", fmt.Errorf("输出目录不存在"))
	}
	if !run {
		return emit(plan, 0)
	}
	if code := require("media"); code != 0 {
		return code
	}
	encoder := "libx264"
	if plan["lossless"] == true {
		encoder = "libx264rgb"
	}
	if ok, hint := requirement(encoder); !ok {
		return emit(M{"code": "E_DEP", "missing": M{encoder: hint}, "sent": false}, 9)
	}
	if !filepath.IsAbs(animateHome()) || !regular(animatePython()) {
		return emit(M{"code": "E_DEP", "missing": M{"mado": "请配置 VCUT_MADO_HOME，见 docs/animate.md"}, "sent": false}, 9)
	}
	tmp, err := os.MkdirTemp(filepath.Dir(out), ".vcut-animate-")
	if err != nil {
		return problem(6, "E_FILE", err)
	}
	defer os.RemoveAll(tmp)
	stage := filepath.Join(tmp, "render."+str(plan["format"]))
	if plan["source"] != "webp" {
		if err = os.WriteFile(filepath.Join(tmp, "animate_video.py"), []byte(animateVideo), 0600); err != nil {
			return problem(6, "E_FILE", err)
		}
	}
	reply, err := animateProcess(M{"plan": plan, "stage": stage, "player": animatePlayer})
	if err != nil {
		if strings.Contains(err.Error(), "exit status 9 ") || strings.Contains(err.Error(), "ModuleNotFoundError") {
			return emit(M{"code": "E_DEP", "missing": M{"mado": err.Error()}, "sent": false}, 9)
		}
		return problem(11, "E_MEDIA", err)
	}
	frames, _ := reply["verifiedFrames"].(float64)
	if frames < 2 || (plan["source"] != "webp" && frames != float64(plan["frames"].(int))) || !regular(stage) {
		return problem(11, "E_MEDIA", fmt.Errorf("动画帧数校验失败"))
	}
	if err = os.Link(stage, out); err != nil {
		return problem(6, "E_FILE", err)
	}
	plan["state"] = "completed"
	plan["result"] = reply
	return emit(plan, 0)
}
