package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAnimatePlan(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "测试 图.png")
	if err := os.WriteFile(input, []byte("dry run only"), 0600); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "out.mp4")
	a := []string{input, out}
	plan, run, err := animatePlan(a)
	if err != nil || run || plan["sent"] != false || plan["frames"] != 100 || plan["keyColor"] != "#00FF00" || plan["format"] != "mp4" {
		t.Fatal(plan, err)
	}
	t.Setenv("VCUT_MADO_HOME", dir)
	if animate(a) != 0 || animate(append(a, "--run")) != 9 {
		t.Fatal("dry run or missing dependency")
	}
	if _, err = os.Stat(out); !os.IsNotExist(err) {
		t.Fatal("unexpected write")
	}
	if err = os.WriteFile(out, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if animate(append(a, "--run")) != 6 {
		t.Fatal("overwrite")
	}
	if b, err := os.ReadFile(out); err != nil || string(b) != "keep" {
		t.Fatal("existing output changed")
	}
	plan, run, err = animatePlan([]string{input, "--output", filepath.Join(dir, "frames.mp4"), "--run", "--fps", "24", "--seconds", "3", "--choke", "-0.5", "--blink", "0"})
	if err != nil || !run || plan["frames"] != 72 || plan["lossless"] != false || obj(plan["motion"])["blink"] != 0 {
		t.Fatal(plan, err)
	}
	plan, _, err = animatePlan([]string{input, out, "--background", "original"})
	if err != nil || plan["keyColor"] != nil {
		t.Fatal(plan, err)
	}
	webp := filepath.Join(dir, "prior.webp")
	if err := os.WriteFile(webp, []byte("test"), 0600); err != nil {
		t.Fatal(err)
	}
	plan, _, err = animatePlan([]string{webp, out, "--from-webp", "--lossless"})
	if err != nil || plan["source"] != "webp" || plan["lossless"] != true || plan["motion"] != nil {
		t.Fatal(plan, err)
	}
	if _, _, err = animatePlan([]string{webp, out, "--from-webp", "--fps", "20"}); err == nil {
		t.Fatal("conversion accepted changed timing")
	}
	for _, bad := range []string{"bad.mov", "out.mp4 --background city --soft 12", "bad.webp", "bad.zip", "out.mp4 --effect rain", "out.mp4 --from-webp", "out.mp4 --seconds 0", "out.mp4 --seconds 31", "out.mp4 --fps 61", "out.mp4 --fps 0", "out.mp4 --choke NaN", "out.mp4 --soft 101", "out.mp4 --blink 31", "out.mp4 --gaze -1", "out.mp4 --max-side 0", "out.mp4 --background blue", "out.mp4 --output two.zip", "out.mp4 --background original --soft 2", "out.mp4 --no-such-option"} {
		if _, _, e := animatePlan(append([]string{input}, strings.Fields(bad)...)); e == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestAnimateConflictingOutputs(t *testing.T) {
	input := filepath.Join(t.TempDir(), "portrait.png")
	if err := os.WriteFile(input, []byte("plan"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, flags := range []string{"--output a.mp4 --output b.mp4", "--output=a.mp4 -output=b.mp4", "a.mp4 --output=b.mp4"} {
		if _, _, err := animatePlan(append([]string{input}, strings.Fields(flags)...)); err == nil {
			t.Errorf("accepted ambiguous destination %q", flags)
		}
	}
}
