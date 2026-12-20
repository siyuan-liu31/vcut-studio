package main

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

//go:embed effects_worker.py
var effectsWorker string

//go:embed effects.json
var effectsCatalog []byte

func effects(a []string) int {
	if len(a) == 0 {
		return help([]string{"fx"})
	}
	if len(a) == 1 && a[0] == "list" {
		return emit(M{"version": 1, "effects": json.RawMessage(effectsCatalog)}, 0)
	}
	usage := func() int { return problem(2, "E_USAGE", fmt.Errorf("见 vcut help fx")) }
	if len(a) < 2 || a[0] != "plan" {
		return usage()
	}
	f := flag.NewFlagSet("fx", flag.ContinueOnError)
	f.SetOutput(io.Discard)
	fps := f.Int("fps", 60, "")
	manifest := f.String("shots", "", "")
	out := f.String("output", "", "")
	run := f.Bool("run", false, "")
	audio, err := filepath.Abs(a[1])
	if err != nil || !regular(audio) || f.Parse(a[2:]) != nil || f.NArg() != 0 || *fps < 12 || *fps > 120 || *out == "" {
		return usage()
	}
	if *manifest != "" {
		*manifest, err = filepath.Abs(*manifest)
		if err != nil || !regular(*manifest) {
			return usage()
		}
	}
	dest, err := filepath.Abs(*out)
	if err != nil {
		return usage()
	}
	if _, e := os.Lstat(dest); !os.IsNotExist(e) {
		return problem(6, "E_EXISTS", fmt.Errorf("需要未使用的输出目录"))
	}
	report := M{"state": "dry_run", "sent": false, "audio": audio, "manifest": *manifest, "output": dest, "fps": *fps}
	if !*run {
		return emit(report, 0)
	}
	if code := require("media"); code != 0 {
		return code
	}
	py := animePython()
	if p := os.Getenv("VCUT_ANIME_PYTHON"); p != "" && (!filepath.IsAbs(p) || !regular(p)) {
		return usage()
	}
	fail := func(e error) int { return problem(6, "E_FILE", e) }
	tmp, e := os.MkdirTemp(filepath.Dir(dest), ".vcut-effects-")
	if e != nil {
		return fail(e)
	}
	defer os.RemoveAll(tmp)
	if e = os.WriteFile(filepath.Join(tmp, "motion_worker.py"), []byte(motionWorker), 0600); e != nil {
		return fail(e)
	}
	folder := filepath.Join(tmp, "result")
	if e = os.Mkdir(folder, 0700); e != nil {
		return fail(e)
	}
	cmd := exec.Command(py, "-I", "-B", "-c", "import sys;sys.path.insert(0,sys.argv.pop(1))\n"+effectsWorker, tmp, audio, *manifest, folder, fmt.Sprint(*fps))
	cmd.Stdin = bytes.NewReader(effectsCatalog)
	data, e := cmd.CombinedOutput()
	if e != nil {
		msg := strings.TrimSpace(string(data))
		if len(msg) > 1000 {
			msg = msg[len(msg)-1000:]
		}
		if strings.Contains(msg, "ModuleNotFoundError") {
			return problem(9, "E_DEP", fmt.Errorf("请检查动漫引擎的 NumPy 和 OpenCV 环境 %s", msg))
		}
		return problem(11, "E_MEDIA", fmt.Errorf("动效规划失败 %s %w", msg, e))
	}
	buf, e := os.ReadFile(filepath.Join(folder, "plan.json"))
	if e != nil {
		return fail(e)
	}
	var plan struct {
		Cues  []json.RawMessage
		Shots []struct {
			Motion                  string
			Start, End, InputFrames int
		}
	}
	if e = json.Unmarshal(buf, &plan); e != nil {
		return fail(e)
	}
	reviewed := 0
	for _, s := range plan.Shots {
		if s.Motion == "" {
			reviewed++
			continue
		}
		m, e := readMotion(filepath.Join(folder, s.Motion), s.End-s.Start, s.InputFrames)
		if e != nil || m.Frames != s.End-s.Start {
			return problem(11, "E_MEDIA", fmt.Errorf("动效校验失败 %v", e))
		}
	}
	entries, e := os.ReadDir(folder)
	if e != nil {
		return fail(e)
	}
	if e = os.Mkdir(dest, 0700); e != nil {
		return fail(e)
	}
	// Publish the index last, so no reader sees dangling shot references.
	names := []string{}
	for _, ent := range entries {
		if ent.Name() != "plan.json" {
			names = append(names, ent.Name())
		}
	}
	for _, name := range append(names, "plan.json") {
		if e = os.Link(filepath.Join(folder, name), filepath.Join(dest, name)); e != nil {
			return fail(e)
		}
	}
	report["state"] = "completed"
	report["shots"] = len(plan.Shots)
	report["review"] = reviewed
	report["cues"] = len(plan.Cues)
	return emit(report, 0)
}
