package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func voiceFixture(t *testing.T) (string, string) {
	t.Helper()
	dir := t.TempDir()
	source, ref := filepath.Join(dir, "曲 01.mp3"), filepath.Join(dir, "音色.wav")
	for _, p := range []string{source, ref} {
		if e := os.WriteFile(p, []byte("fixture"), 0600); e != nil {
			t.Fatal(e)
		}
	}
	return source, ref
}
func TestVoicePlan(t *testing.T) {
	source, ref := voiceFixture(t)
	args := []string{"convert", source, "--reference", ref}
	plan, run, err := voicePlan(args)
	if err != nil || run || plan["mix"] != true || plan["separate"] != true || plan["steps"] != 36 || plan["sent"] != false {
		t.Fatal(plan, run, err)
	}
	path := filepath.Join(filepath.Dir(source), "曲 01.converted.wav")
	if plan["jobs"].([]M)[0]["output"] != path {
		t.Fatal(plan)
	}
	if _, e := os.Lstat(path); !os.IsNotExist(e) {
		t.Fatal("dry run wrote output")
	}
	for _, flag := range []string{"--vocals-only", "--dry-input"} {
		p, run, e := voicePlan(append(args, flag, "--run"))
		if e != nil || !run || p["mix"] != false || p["separate"] != (flag == "--vocals-only") {
			t.Fatal(flag, p, run, e)
		}
	}
	batch, _, e := voicePlan([]string{"convert", source, ref, "--reference", ref, "--output-dir", t.TempDir()})
	if e != nil || len(batch["jobs"].([]M)) != 2 {
		t.Fatal(batch, e)
	}
}
func TestVoiceGuards(t *testing.T) {
	source, ref := voiceFixture(t)
	base := []string{"convert", source, "--reference", ref}
	out := filepath.Join(t.TempDir(), "new.wav")
	for _, bad := range [][]string{
		{"--vocals-only", "--dry-input"}, {"--vocals-only", "--vocal-output", out}, {"--steps", "0"}, {"--duration", "NaN"}, {"--duration", "0"}, {"--start", "-1"}, {"--start", "Inf"},
		{"--duration", "0.3"}, {"--reference", "missing", "--reference", ref}, {"--output", ref, "--output", out}, {"--output", out, "--vocal-output", out}, {"--output", out, "--output-dir", t.TempDir()}, {"--output", out + ".mp3"}, {"--output", ""}, {"--steps", "101"},
	} {
		if _, _, e := voicePlan(append(base, bad...)); e == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	if _, _, e := voicePlan(append(base, "--output", ref)); !errors.Is(e, os.ErrExist) {
		t.Fatal(e)
	}
	if _, _, e := voicePlan([]string{"convert", source, source, "--reference", ref}); !errors.Is(e, os.ErrExist) {
		t.Fatal(e)
	}
}
func TestVoiceDiscovery(t *testing.T) {
	t.Setenv("VCUT_VOICE_HOME", t.TempDir())
	if missing("voice")["seed-vc"] == nil {
		t.Fatal("missing runtime not reported")
	}
	for _, file := range []string{"SKILL.md", "SKILL.zh-CN.md"} {
		b, e := assets.ReadFile("skills/vcut/" + file)
		if e != nil || !strings.Contains(string(b), "vcut voice convert") || !strings.Contains(string(b), "vcut deps voice") {
			t.Fatal(file, e)
		}
	}
	if !strings.Contains(overview, "voice convert") || !strings.Contains(pages["voice"], "--reference") {
		t.Error("not discoverable")
	}
}
func TestVoicePreflight(t *testing.T) {
	for _, bin := range []string{"ffmpeg", "ffprobe"} {
		if _, e := exec.LookPath(bin); e != nil {
			t.Skip(bin)
		}
	}
	dir := t.TempDir()
	in, out := filepath.Join(dir, "test.wav"), filepath.Join(dir, "out.wav")
	if e := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "sine=frequency=211:duration=2", in).Run(); e != nil {
		t.Fatal(e)
	}
	t.Setenv("VCUT_VOICE_HOME", dir)
	args := []string{"voice", "convert", in, "--reference", in, "--output", out}
	if cli(args) != 0 || cli(append(args, "--run")) != 9 || cli(append(args, "--start", "4")) != 2 {
		t.Fatal("preflight/dep check")
	}
	if _, e := os.Lstat(out); !os.IsNotExist(e) {
		t.Fatal("unexpected output")
	}
}

func TestVoiceConcurrentOutput(t *testing.T) {
	a, b := voiceFixture(t)
	stem := filepath.Join(filepath.Dir(a), "stem.wav")
	paths := map[string]string{"output": a, "vocalOutput": b}
	job := M{"output": b, "vocalOutput": stem}
	if err := linkVoiceOutputs(paths, job); !errors.Is(err, os.ErrExist) || regular(stem) || !regular(b) {
		t.Fatal("partial output or lost destination", err)
	}
	job["vocalOutput"] = a
	if err := linkVoiceOutputs(paths, job); !errors.Is(err, os.ErrExist) || !regular(a) {
		t.Fatal("lost existing stem", err)
	}
}
