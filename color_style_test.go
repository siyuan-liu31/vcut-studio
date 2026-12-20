package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
)

func TestStyleLibrary(t *testing.T) {
	dir := t.TempDir()
	lib := styleLibrary(filepath.Join(dir, "library"))
	var run = func(args ...string) M {
		t.Helper()
		r, e := lib.command(args)
		if e != nil {
			t.Fatal(args, e)
		}
		return r
	}
	reject := func(args ...string) {
		t.Helper()
		if _, e := lib.command(args); e == nil {
			t.Fatal("accepted", args)
		}
	}
	path := filepath.Join(dir, "grade.json")
	g, _ := presetGrade("warm")
	raw, _ := json.Marshal(g)
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	name := "晚霞 1"
	run("save", name, "--grade", path)
	if _, err := os.Stat(string(lib)); !os.IsNotExist(err) {
		t.Fatal("dry-run created directory")
	}
	for _, bad := range []string{"", "..", "../bad", "foo/bar", "a\\b", "/abs", "default", "Default", "default.json", "--run", "test\n", " x", "x."} {
		reject("save", bad, "--grade", path, "--run")
	}
	reject("save", name, "--grade", path, "--vision", "full")
	reject("save", name, "--reference", "foo", "--grade", path)
	reject("save", name, "--reference", "foo", "--ref-rotate", "ccw")
	reject("save", name, "--grade", path, "--stage", "1")
	reject("default", "missing", "--run")
	run("save", name, "--grade", path, "--run")
	reject("save", name, "--grade", path, "--run")
	run("default", name)
	if run("list")["default"] != "" {
		t.Fatal("dry-run selected default")
	}
	run("default", name, "--run")
	if run("default")["default"] != name || len(run("list")["styles"].([]M)) != 1 {
		t.Fatal("wrong default")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	reject("remove", name, "--run")
	for _, row := range []struct {
		name, source string
		bypass       bool
		want         colorGrade
	}{
		{"", "default", false, g}, {name, "named", false, g}, {"", "bypass", true, neutralGrade()},
	} {
		report := M{}
		got, r, e := lib.resolve(row.name, row.bypass, report)
		if e != nil || r != nil || got != row.want || report["styleSource"] != row.source {
			t.Fatal(row, got, e, report)
		}
	}
	if _, _, e := lib.resolve("missing", false, M{}); e == nil {
		t.Fatal("unknown style fell back")
	}
	run("clear-default")
	if run("default")["default"] != name {
		t.Fatal("dry-run cleared selection")
	}
	run("clear-default", "--run")
	if !regular(lib.path(name)) {
		t.Fatal("lost style on clear")
	}
	run("remove", name)
	if !regular(lib.path(name)) {
		t.Fatal("dry-run removed style")
	}
	run("remove", name, "--run")
	if g, r, e := lib.resolve("", false, M{}); e != nil || r != nil || g != neutralGrade() {
		t.Fatal(g, e)
	}
	if len(run("list")["styles"].([]M)) != 0 {
		t.Fatal("style still listed")
	}
	if err := os.WriteFile(lib.path("default"), []byte(`{"name":"../bad"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, e := lib.resolve("", false, M{}); e == nil {
		t.Fatal("bad default pointer")
	}
}

func TestStyleVideo(t *testing.T) {
	for _, b := range []string{"ffmpeg", "ffprobe"} {
		if _, e := exec.LookPath(b); e != nil {
			t.Skip(b)
		}
	}
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
	lib := colorStyles()
	if string(lib) != filepath.Join(dir, ".local", "share", "vcut", "styles") {
		t.Fatal("unexpected path", lib)
	}
	path := func(file string) string { return filepath.Join(dir, file) }
	src, ref := path("target.mp4"), path("ref.mp4")
	for j, file := range []string{src, ref} {
		if err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", []string{"testsrc2=s=144x80:r=24:d=1", "color=c=0x5588cc:s=144x80:r=24:d=1"}[j], "-c:v", "libx264", file).Run(); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{{"save", "A", "--reference", ref, "--stage", "1", "--run"}, {"default", "A", "--run"}, {"save", "B", "--reference", src, "--stage", "2", "--run"}} {
		if _, err := lib.command(args); err != nil {
			t.Fatal(args, err)
		}
	}
	run := func(args ...string) M {
		t.Helper()
		o, e := parseColor(args)
		if e != nil {
			t.Fatal(args, e)
		}
		m, e := o.execute()
		if e != nil {
			t.Fatal(e)
		}
		return m
	}
	args := []string{"apply", src, "--output", path("unused.mp4")}
	if r := run(append(args, "--style", "B", "--reference", ref)...); r["styleSource"] != "reference" || r["ignoredStyle"] != "B" {
		t.Fatal("reference precedence")
	}
	if err := os.Remove(ref); err != nil {
		t.Fatal(err)
	}
	if r := run(append(args, "--style", "B", "--strength", "53")...); r["styleName"] != "B" || r["grade"].(adaptiveRecipe).Strength != 53 {
		t.Fatal("named")
	}
	if r := run(append(args, "--grade", lib.path("B"))...); r["styleSource"] != "grade" {
		t.Fatal("locked grade")
	}
	if r := run(append(args, "--preset", "warm")...); r["styleSource"] != "preset" {
		t.Fatal("preset")
	}
	if r := run(append(args, "--no-style")...); r["grade"] != neutralGrade() {
		t.Fatal("bypass")
	}
	report := run("preview", src, "--output", path("look.html"), "--run")
	blob, err := os.ReadFile(path("look.html"))
	if err != nil || !bytes.Contains(blob, []byte(`"styleName":"A"`)) || report["grade"].(adaptiveRecipe).Style.Stage != 1 {
		t.Fatal("preview", err)
	}
	for _, bad := range [][]string{{"--style", "A", "--preset", "warm"}, {"--style", "../bad"}, {"--no-style", "--style", "B"}, {"--no-style", "--reference", src}, {"--style", "A", "--vision", "full"}, {"--style", "A", "--grade", ref}} {
		if _, err := parseColor(append(args, bad...)); err == nil {
			t.Fatal(bad)
		}
	}
}

func TestStyleDamagedSelection(t *testing.T) {
	lib := styleLibrary(t.TempDir())
	raw, _ := json.Marshal(neutralGrade())
	if err := os.WriteFile(lib.path("Sunset"), raw, 0600); err != nil {
		t.Fatal(err)
	}
	bad := []byte("{broken")
	damaged := lib.path("default")
	if err := os.WriteFile(damaged, bad, 0600); err != nil {
		t.Fatal(err)
	}
	report, err := lib.command([]string{"list"})
	if err != nil || report["defaultError"] == nil || len(report["styles"].([]M)) != 1 {
		t.Fatalf("other styles must stay visible: %v %v", report, err)
	}
	if _, _, err := lib.resolve("", false, M{}); err == nil {
		t.Fatal("silently ignored invalid default")
	}
	if _, err := lib.command([]string{"clear-default"}); err != nil || !regular(damaged) {
		t.Fatal("preview changed damaged selection", err)
	}
	report, err = lib.command([]string{"clear-default", "--run"})
	if err != nil || regular(damaged) || !regular(lib.path("Sunset")) {
		t.Fatal("could not recover", err)
	}
	saved, err := os.ReadFile(str(report["backup"]))
	if err != nil || !bytes.Equal(saved, bad) {
		t.Fatal("original default not backed up", err)
	}
}

func TestHaldCapability(t *testing.T) {
	if os.PathSeparator == '\\' {
		t.Skip("shell fixture")
	}
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	script := filepath.Join(dir, "ffmpeg")
	for _, tc := range []struct {
		options string
		want    bool
	}{{"interp nearest", false}, {"ts_sync_mode default nearest", true}} {
		body := "#!/bin/sh\ncase \"$2\" in\n-filters) echo haldclut;;\n-h) echo '" + tc.options + "';;\nesac\n"
		if err := os.WriteFile(script, []byte(body), 0700); err != nil {
			t.Fatal(err)
		}
		if ok, _ := requirement("haldclut"); ok != tc.want {
			t.Fatalf("ts_sync_mode detection for %q = %v", tc.options, ok)
		}
	}
}

func TestGradeDependencies(t *testing.T) {
	full := &adaptiveRecipe{Style: &referenceStyle{Stage: 2, Glow: .4, Grain: .2, Vignette: .3}}
	for _, tc := range []struct {
		recipe   *adaptiveRecipe
		strength int
		want     []string
	}{
		{nil, 100, []string{"libx264", "lut3d"}},
		{&adaptiveRecipe{Version: 2}, 100, []string{"libx264", "haldclut"}},
		{full, 0, []string{"libx264", "haldclut"}},
		{full, 100, []string{"libx264", "haldclut", "unsharp", "lutyuv", "lutrgb", "gblur", "blend", "noise", "vignette"}},
	} {
		if got := colorFilters(tc.recipe, tc.strength); !slices.Equal(got, tc.want) {
			t.Fatal(got)
		}
	}
}
