package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestColorVisionProfile(t *testing.T) {
	for _, bad := range []string{"match a --vision full", "match a --reference r --vision full --static", "match a --reference r --ref-rotate cw", "match a --reference r --vision test", "match a --reference r --vision semantic --ref-rotate bad", "apply a --output z.mp4 --grade g --vision full"} {
		if _, err := parseColor(strings.Fields(bad)); err == nil {
			t.Fatal(bad)
		}
	}
	a := visualFrame{Embedding: make([]byte, 512), Layout: bytes.Repeat([]byte{8}, 16), Person: []float64{.25, .5, .4, .6, .9}}
	a.Embedding[2] = 127
	b := a
	b.Person = []float64{.75, .5, .4, .6, .9}
	if visualCost(a, b) <= visualCost(a, a) {
		t.Fatal("centre ignored")
	}
	c := a
	c.Embedding = make([]byte, 512)
	c.Embedding[2] = 129
	if visualCost(a, c) < 1 {
		t.Fatal("signed cosine")
	}
	d := a
	d.Person = nil
	d.Layout = make([]byte, 16)
	d.Layout[1] = 127
	if visualCost(a, d) <= visualCost(a, b) {
		t.Fatal("missing layout fallback")
	}
	s := uniformColor(54, 62, 123).stats
	rec := adaptiveRecipe{Strength: 100, Version: 4, Style: &referenceStyle{Stage: 2, Frames: []int{2, 19}, Light: []float64{0, 0}}, Reference: []colorStats{s, s}, Vision: &visionProfile{"full", "ccw", []visualFrame{b, a}}}
	if err := rec.validate(); err != nil {
		t.Fatal(err)
	}
	if rec.rankFrame(s, []float64{visualCost(a, b), visualCost(a, a)}).nearest != 19 {
		t.Fatal("ranking")
	}
	file := filepath.Join(t.TempDir(), "profile.json")
	data, _ := json.Marshal(rec)
	if err := os.WriteFile(file, data, 0600); err != nil {
		t.Fatal(err)
	}
	if _, r, err := readRecipe(file); err != nil || !reflect.DeepEqual(*r, rec) {
		t.Fatal(err)
	}
	for _, bad := range []visualFrame{{}, {Embedding: a.Embedding}, {Embedding: a.Embedding, Layout: a.Layout, Person: []float64{.2, 1, 1, .5, .9}}} {
		rec.Vision.Frames[0] = bad
		if rec.validate() == nil {
			t.Fatal("malformed profile accepted")
		}
	}
	rec.Vision = nil
	if rec.validate() == nil {
		t.Fatal("v4 without vision")
	}
}

func TestColorManyKeys(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg")
	}
	ids := make([]int, 130)
	for i := range ids {
		ids[i] = 2 * i
	}
	cmd := exec.Command("ffmpeg", "-nostdin", "-v", "error", "-f", "lavfi", "-i", "testsrc=size=16x16:rate=26:duration=10", "-vf", "select='"+selectKeys(ids)+"'", "-fps_mode", "passthrough", "-pix_fmt", "rgb24", "-f", "rawvideo", "-")
	if data, err := cmd.Output(); err != nil || len(data) != 130*16*16*3 {
		t.Fatal(len(data), err)
	}
}

func TestColorVisionLocal(t *testing.T) {
	if os.Getenv("VCUT_TEST_VISION") != "1" {
		t.Skip("optional local vision models")
	}
	dir := t.TempDir()
	t.Setenv("VCUT_COLOR_CACHE", filepath.Join(dir, "cache"))
	video := filepath.Join(dir, "test.mp4")
	if err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "testsrc2=s=144x80:r=24:d=2", "-c:v", "libx264", video).Run(); err != nil {
		t.Fatal(err)
	}
	profile := filepath.Join(dir, "out.json")
	run := func(args ...string) M {
		t.Helper()
		o, e := parseColor(args)
		if e != nil {
			t.Fatal(e)
		}
		m, e := o.execute()
		if e != nil {
			t.Fatal(e)
		}
		return m
	}
	dry := run("match", video, "--reference", video, "--ref-range", "0.5:1.6", "--vision", "full", "--ref-rotate", "ccw")
	if dry["reference"].(M)["cache"] != "miss" || regular(dry["reference"].(M)["cacheFile"].(string)) {
		t.Fatal("preflight wrote cache")
	}
	m := run("match", video, "--reference", video, "--ref-range", "0.5:1.6", "--vision", "full", "--ref-rotate", "ccw", "--output", profile, "--run")
	if m["reference"].(M)["cache"] != "created" {
		t.Fatal("missing cache")
	}
	hit := run("match", video, "--reference", video, "--ref-range", "0.5:1.6", "--vision", "full", "--ref-rotate", "ccw", "--stage", "1", "--strength", "67")
	if hit["reference"].(M)["cache"] != "hit" || hit["grade"].(adaptiveRecipe).Style.Stage != 1 || hit["grade"].(adaptiveRecipe).Strength != 67 {
		t.Fatal("cache reused local options")
	}
	path := hit["reference"].(M)["cacheFile"].(string)
	if err := os.WriteFile(path, []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	repair := run("match", video, "--reference", video, "--ref-range", "0.5:1.6", "--vision", "full", "--ref-rotate", "ccw", "--run", "--output", filepath.Join(dir, "repair.json"))
	if _, ok := loadReference(path); !ok || !reflect.DeepEqual(m["grade"], repair["grade"]) {
		t.Fatal("failed to rebuild cache")
	}
	a := run("preview", video, "--grade", profile, "--output", filepath.Join(dir, "out.html"), "--run")
	if !reflect.DeepEqual(m["adaptive"], a["adaptive"]) {
		t.Fatal("grade reuse differs")
	}
}

func TestVisionFilterFile(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg")
	}
	ids := make([]int, 1024)
	for i := range ids {
		ids[i] = i * 2
	}
	filter := "select='" + selectKeys(ids) + "'"
	if len(filter) <= 20000 {
		t.Fatal("fixture must exercise file-based filter")
	}
	path := filepath.Join(t.TempDir(), "long filter.txt")
	if err := os.WriteFile(path, []byte(filter), 0600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("ffmpeg", "-v", "error", "-nostdin", "-f", "lavfi", "-i", "testsrc=size=16x16:rate=256:duration=8", visionFilterFileOption(), path, "-fps_mode", "passthrough", "-pix_fmt", "rgb24", "-f", "rawvideo", "-")
	if out, err := cmd.Output(); err != nil || len(out) != len(ids)*16*16*3 {
		t.Fatalf("file-based select returned %d bytes, %v", len(out), mediaError(err))
	}
}
