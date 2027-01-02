package main

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

//go:embed voice_worker.py
var voiceWorker string

func voiceHome() string { return first(os.Getenv("VCUT_VOICE_HOME"), filepath.Join(root(), "voice")) }

func voicePython() string {
	if runtime.GOOS == "windows" {
		return filepath.Join(voiceHome(), ".venv", "Scripts", "python.exe")
	}
	return filepath.Join(voiceHome(), ".venv", "bin", "python")
}

func voiceProcess(req M) (M, error) {
	data, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(voicePython(), "-I", "-B", "-X", "utf8", "-c", voiceWorker)
	cmd.Dir = voiceHome()
	cmd.Stdin = bytes.NewReader(data)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	b, err := cmd.Output()
	if err != nil {
		msg := strings.TrimSpace(stderr.String())
		if len(msg) > 1200 {
			msg = msg[len(msg)-1200:]
		}
		return nil, fmt.Errorf("voice %w %s", err, msg)
	}
	var reply M
	err = json.Unmarshal(b, &reply)
	return reply, err
}

func voiceCheck() (bool, string) {
	const hint = "检查 VCUT_VOICE_HOME 的 Seed-VC 离线运行环境，见 docs/voice.md"
	if !filepath.IsAbs(voiceHome()) || !regular(voicePython()) {
		return false, hint
	}
	reply, err := voiceProcess(M{"check": true})
	if err != nil {
		return false, fmt.Sprintf("%s。%v", hint, err)
	}
	return reply["ready"] == true, hint
}

func voicePlan(args []string) (M, bool, error) {
	usage := errors.New("用法 vcut voice convert 输入音频... --reference 音色.wav [--output 输出.wav] [--run]，见 vcut help voice")
	if len(args) < 2 || args[0] != "convert" {
		return nil, false, usage
	}
	var inputs []string
	tail := args[1:]
	for len(tail) > 0 && !strings.HasPrefix(tail[0], "-") {
		inputs = append(inputs, tail[0])
		tail = tail[1:]
	}
	f := flag.NewFlagSet("voice", flag.ContinueOnError)
	f.SetOutput(io.Discard)
	ref := f.String("reference", "", "")
	output := f.String("output", "", "")
	dir := f.String("output-dir", "", "")
	stem := f.String("vocal-output", "", "")
	dry := f.Bool("dry-input", false, "")
	only := f.Bool("vocals-only", false, "")
	run := f.Bool("run", false, "")
	steps := f.Int("steps", 36, "")
	start := f.Float64("start", 0, "")
	length := f.Float64("duration", 0, "")
	// flag.FlagSet normally accepts last-value-wins, which can silently
	// change the selected reference or output on a batch.
	flags := map[string]bool{}
	for i := 0; i < len(tail); i++ {
		name, _, hasValue := strings.Cut(strings.TrimLeft(tail[i], "-"), "=")
		if flags[name] {
			return nil, false, fmt.Errorf("重复选项 --%s", name)
		}
		flags[name] = true
		if !hasValue && !contains("run dry-input vocals-only", name) {
			i++
		}
	}
	if err := f.Parse(tail); err != nil {
		return nil, false, err
	}
	bad := false
	f.Visit(func(v *flag.Flag) {
		if v.Value.String() == "" || v.Name == "duration" && *length < 1 {
			bad = true
		}
	})
	if bad || len(inputs) == 0 || f.NArg() != 0 || *ref == "" ||
		*steps < 1 || *steps > 100 || !finiteTime(*start) || !finiteTime(*length) ||
		(*dir != "" && *output != "") || (len(inputs) > 1 && (*output != "" || *stem != "")) ||
		(*stem != "" && (*dry || *only)) || (*dry && *only) {
		return nil, false, usage
	}
	reference, err := filepath.Abs(*ref)
	if err != nil || !regular(reference) {
		return nil, false, errors.New("请指定有效的本地参考音色文件")
	}
	jobs := []M{}
	seen := map[string]bool{}
	for _, name := range inputs {
		path, err := filepath.Abs(name)
		if err != nil || !regular(path) {
			return nil, false, fmt.Errorf("输入文件无效 %q", name)
		}
		out := *output
		if out == "" {
			base := filepath.Base(path)
			out = filepath.Join(first(*dir, filepath.Dir(path)), strings.TrimSuffix(base, filepath.Ext(base))+".converted.wav")
		}
		job := M{"input": path}
		for field, p := range map[string]string{"output": out, "vocalOutput": *stem} {
			if p == "" {
				continue
			}
			abs, e := filepath.Abs(p)
			if e != nil || !strings.EqualFold(filepath.Ext(abs), ".wav") {
				return nil, false, usage
			}
			parent, e := filepath.EvalSymlinks(filepath.Dir(abs))
			if e != nil {
				return nil, false, e
			}
			if st, e := os.Stat(parent); e != nil || !st.IsDir() {
				return nil, false, fmt.Errorf("无效输出目录 %s", parent)
			}
			key := strings.ToLower(filepath.Join(parent, filepath.Base(abs)))
			if _, e := os.Lstat(abs); e == nil || seen[key] {
				return nil, false, fmt.Errorf("%w，输出路径冲突 %s", os.ErrExist, abs)
			} else if !os.IsNotExist(e) {
				return nil, false, e
			}
			seen[key] = true
			job[field] = abs
		}
		jobs = append(jobs, job)
	}
	return M{"state": "dry_run", "sent": false, "engine": "seed-vc", "reference": reference, "steps": *steps, "start": *start, "duration": *length, "separate": !*dry, "mix": !*only && !*dry, "jobs": jobs}, *run, nil
}

// Write and validate private staging files before linking into the selected destinations.
func renderVoice(plan, job M) (M, error) {
	tmp, err := os.MkdirTemp(filepath.Dir(str(job["output"])), ".vcut-voice-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	paths := map[string]string{"output": filepath.Join(tmp, "result.wav")}
	if stem := str(job["vocalOutput"]); stem != "" {
		extra, err := os.MkdirTemp(filepath.Dir(stem), ".vcut-stem-")
		if err != nil {
			return nil, err
		}
		defer os.RemoveAll(extra)
		paths["vocalOutput"] = filepath.Join(extra, "converted.wav")
	}
	reply, err := voiceProcess(M{"plan": pick(plan, "reference", "start", "duration", "steps", "separate", "mix"), "input": job["input"], "stage": paths})
	if err != nil {
		return nil, err
	}
	if frames, _ := reply["samples"].(float64); frames < 1 {
		return nil, errors.New("无效音频长度")
	}
	for _, path := range paths {
		meta, e := probe(path)
		if e != nil || meta["audio"] != "pcm_s24le" {
			return nil, errors.New("换声 WAV 校验失败")
		}
	}
	if err := linkVoiceOutputs(paths, job); err != nil {
		return nil, err
	}
	return reply, nil
}

func linkVoiceOutputs(paths map[string]string, job M) error {
	stem, target := paths["vocalOutput"], str(job["vocalOutput"])
	if stem == "" {
		return os.Link(paths["output"], str(job["output"]))
	}
	if err := os.Link(stem, target); err != nil {
		return err
	}
	if err := os.Link(paths["output"], str(job["output"])); err != nil {
		// Roll back our own stem if another writer claimed the mix.
		src, a := os.Stat(stem)
		dst, b := os.Lstat(target)
		if a == nil && b == nil && os.SameFile(src, dst) {
			return errors.Join(err, os.Remove(target))
		}
		return err
	}
	return nil
}

func voice(args []string) int {
	if len(args) == 0 || contains("-h --help", args[len(args)-1]) {
		return help([]string{"voice"})
	}
	plan, run, err := voicePlan(args)
	if errors.Is(err, os.ErrExist) {
		return problem(2, "E_EXISTS", err)
	}
	if err != nil {
		return problem(2, "E_USAGE", err)
	}
	if code := require("probe"); code != 0 {
		return code
	}
	jobs := plan["jobs"].([]M)
	for _, job := range append([]M{{"input": plan["reference"]}}, jobs...) {
		m, err := probe(str(job["input"]))
		if err != nil || m["audio"] == nil {
			return problem(11, "E_MEDIA", fmt.Errorf("无法读取音轨 %s", job["input"]))
		}
		if d, e := seconds(str(m["duration"])); e == nil {
			if job["output"] != nil {
				d -= plan["start"].(float64)
			}
			if d < 1 {
				return problem(2, "E_USAGE", errors.New("输入或参考音频可用时长不足 1 秒"))
			}
		}
	}
	if !run {
		return emit(plan, 0)
	}
	if code := require("voice"); code != 0 {
		return code
	}
	for _, job := range jobs {
		r, err := renderVoice(plan, job)
		if err != nil {
			plan["state"] = "failed"
			plan["code"] = "E_MEDIA"
			job["error"] = err.Error()
			return emit(plan, 11)
		}
		job["result"] = r
	}
	plan["state"] = "completed"
	return emit(plan, 0)
}
