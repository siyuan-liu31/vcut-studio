package main

import (
	"encoding/json"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
)

func TestRetimeClock(t *testing.T) {
	src := clipStats{FPS: 60, Frames: 60, Seconds: 1, Width: 320, Height: 180}
	for _, tt := range []struct {
		o    retimeOptions
		fps  string
		n    int
		step float64
	}{
		{retimeOptions{speed: "2"}, "60", 30, 2. / 60},
		{retimeOptions{speed: "0.5"}, "60", 120, .5 / 60},
		{retimeOptions{speed: "1"}, "30", 30, 1. / 30},
		{retimeOptions{frames: "26"}, "60000/1001", 26, 1. / 26},
	} {
		c, err := planAnimeWithTiming("interpolate", "2d", "", tt.fps, src, tt.o, "")
		if err != nil || c.Frames != tt.n || len(c.positions) != tt.n || c.dependencies() != "interpolate" {
			t.Fatal(c, err)
		}
		for i, v := range c.positions {
			if math.Abs(v-tt.step*float64(i)) > 1e-9 {
				t.Fatal(i, v)
			}
		}
	}
	for _, bad := range []retimeOptions{{speed: "NaN"}, {speed: "Inf"}, {speed: "0"}, {speed: "-1"}, {speed: "2", frames: "20"}, {speed: "1", curve: "linear"}, {frames: "-1"}, {frames: "250001"}, {frames: "0"}, {curve: "bad.csv"}, {frames: "1", curve: "fast-slow"}} {
		if _, e := planAnimeWithTiming("enhance", "3d", "", "", src, bad, ""); e == nil {
			t.Error(bad)
		}
	}
	for _, args := range [][]string{
		{"upscale", "a", "b", "--engine", "anime", "--speed", "2"},
		{"interpolate", "a", "b", "--curve", "fast-slow"},
		{"enhance", "a", "b", "--frames", "20"},
	} {
		if cli(args) != 2 {
			t.Fatal(args)
		}
	}
}
func TestRetimeAnchors(t *testing.T) {
	path := filepath.Join(t.TempDir(), "timing.csv")
	write := func(s string) {
		t.Helper()
		if e := os.WriteFile(path, []byte(s), 0600); e != nil {
			t.Fatal(e)
		}
	}
	const header = "\ufeffoutput_frame,source_seconds\r\n"
	write(header + "0,0\n2,0.25\n14,0.25\n15,0.63\n93,0.88\n")
	points, e := readAnchors(path, "", 1)
	if e != nil {
		t.Fatal(e)
	}
	out := sampleAnchors(points)
	if !slices.IsSorted(out) || len(out) != 94 {
		t.Fatal(out)
	}
	for _, p := range points {
		if out[p.frame] != p.seconds {
			t.Fatal(p)
		}
	}
	for _, v := range out[2:15] {
		if v != .25 {
			t.Fatal("hold drifted")
		}
	}
	if e := writeTimeMap(path, out); e != nil {
		t.Fatal(e)
	}
	_, replay, e := (retimeOptions{curve: path}).positions("", clipStats{Seconds: 1}, 60)
	if e != nil || !slices.Equal(out, replay) {
		t.Fatal("replay", e)
	}
	if _, _, err := (retimeOptions{curve: path, frames: "2"}).positions("", clipStats{Seconds: 1}, 60); err == nil {
		t.Fatal("length conflict")
	}
	for _, bad := range []string{"", "0,0\n0,.5", "1,.1", "0,-.2", "0,NaN", "0,.2\n1,.1", "0,0\n1,1", "0,0\n250000,.1", "0,0,2", "0,0\n-3,.3"} {
		write(header + bad)
		if _, err := readAnchors(path, "", 1); err == nil {
			t.Error("accepted", bad)
		}
	}
	write("output_frame,source_m\n0,0")
	if _, err := readAnchors(path, "", 1); err == nil {
		t.Error("unknown unit")
	}
}
func TestRetimeProbeAndProtection(t *testing.T) {
	for _, x := range []string{"ffmpeg", "ffprobe"} {
		if _, e := exec.LookPath(x); e != nil {
			t.Skip(x)
		}
	}
	dir := t.TempDir()
	input := filepath.Join(dir, "source.mp4")
	if e := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "color=blue:s=64x64:r=8:d=1", "-c:v", "mpeg4", input).Run(); e != nil {
		t.Fatal(e)
	}
	src, e := videoStats(input)
	if e != nil {
		t.Fatal(e)
	}
	for _, mode := range []string{"fast-slow", "slow-fast", "fast-slow-fast"} {
		c, e := planAnimeWithTiming("enhance", "2d", "", "8", src, retimeOptions{curve: mode, frames: "11"}, input)
		if e != nil || c.dependencies() != "enhance" || c.Frames != 11 || !slices.IsSorted(c.positions) || c.positions[0] != 0 || c.positions[10] != .875 {
			t.Fatal(c, e)
		}
		if mode == "fast-slow" && c.positions[5] <= .4375 || mode == "slow-fast" && c.positions[5] >= .4375 {
			t.Fatal(mode)
		}
	}
	path := filepath.Join(dir, "cue.csv")
	if e := os.WriteFile(path, []byte("output_frame,source_frame\n0,0\n4,1.5\n8,7\n"), 0600); e != nil {
		t.Fatal(e)
	}
	c, e := planAnimeWithTiming("interpolate", "3d", "", "60", src, retimeOptions{curve: path}, input)
	if e != nil || c.Frames != 9 || c.positions[4] != .1875 || c.positions[8] != .875 {
		t.Fatal(c, e)
	}
	dest := filepath.Join(dir, "dest.mp4")
	if runAnime(c, src, input, dest, false, false) != 0 {
		t.Fatal("dry run")
	}
	for _, name := range []string{dest, dest + ".curve.csv"} {
		if _, e := os.Stat(name); !os.IsNotExist(e) {
			t.Fatal("dry run produced", name)
		}
	}
	if e := os.WriteFile(dest+".curve.csv", []byte("keep"), 0600); e != nil {
		t.Fatal(e)
	}
	if runAnime(c, src, input, dest, true, false) != 2 {
		t.Fatal("overwrote curve")
	}
	if b, e := os.ReadFile(dest + ".curve.csv"); e != nil || string(b) != "keep" {
		t.Fatal(e)
	}
	if err := os.WriteFile(path, []byte("output_frame,source_frame\n0,0\n1,8\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, e := readAnchors(path, input, 1); e == nil {
		t.Fatal("out of bounds")
	}
}

// Opt in with a local model installation. No private footage or network required.
func TestRetimeIntegration(t *testing.T) {
	if os.Getenv("VCUT_TEST_ANIME") != "1" {
		t.Skip("needs local offline anime runtime")
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "test.mp4")
	if err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "testsrc2=s=192x128:r=24:d=1", "-an", "-c:v", "libx264", src).Run(); err != nil {
		t.Fatal(err)
	}
	var replay string
	for _, tt := range []struct {
		name, option, value string
		n                   int
	}{
		{"double", "--speed", "2", 12}, {"slow", "--speed", "0.5", 48}, {"ramp", "--curve", "fast-slow", 26}, {"replay", "--curve", "", 26},
	} {
		dest := filepath.Join(dir, tt.name+".mp4")
		if tt.name == "replay" {
			tt.value = replay
		}
		args := []string{"interpolate", src, dest, "--engine", "anime", "--fps", "24", tt.option, tt.value}
		if tt.name == "ramp" {
			args = append(args, "--frames", "26")
			replay = dest + ".curve.csv"
		}
		if cli(args) != 0 {
			t.Fatal(args)
		}
		if _, e := os.Stat(dest + ".curve.csv"); !os.IsNotExist(e) {
			t.Fatal("dry run wrote map")
		}
		if cli(append(args, "--run")) != 0 {
			t.Fatal(args)
		}
		result, e := videoStats(dest)
		if e != nil || result.Frames != tt.n || math.Abs(result.Seconds-float64(tt.n)/24) > 1e-6 || result.FPS != 24 || result.Audio {
			t.Fatal(result, e)
		}
		points, e := readAnchors(dest+".curve.csv", src, 1)
		if e != nil || len(points) != tt.n {
			t.Fatal(tt.name, e)
		}
		if tt.name == "replay" {
			original, e := readAnchors(replay, src, 1)
			if e != nil || !slices.Equal(original, points) {
				t.Fatal(e, "map mismatch")
			}
		}
	}
}

// A real gap between two different frames is not a run of duplicate drawings.
func TestLowFPSCurveInterpolation(t *testing.T) {
	if os.Getenv("VCUT_TEST_ANIME") != "1" {
		t.Skip("needs offline anime runtime")
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "sample.mp4")
	if err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "testsrc2=s=192x128:r=2:d=1", "-an", "-c:v", "libx264", src).Run(); err != nil {
		t.Fatal(err)
	}
	csv := filepath.Join(dir, "points.csv")
	if err := os.WriteFile(csv, []byte("output_frame,source_frame\n0,0\n1,0.5\n2,0.5\n3,1\n"), 0600); err != nil {
		t.Fatal(err)
	}
	var firstMap []byte
	for _, op := range []string{"interpolate", "enhance"} {
		dest := filepath.Join(t.TempDir(), op+".mp4")
		if cli([]string{op, src, dest, "--engine", "anime", "--fps", "60000/1001", "--style", "2d", "--curve", csv, "--keep-work", "--run"}) != 0 {
			t.Fatal(op)
		}
		matches, err := filepath.Glob(filepath.Join(filepath.Dir(dest), ".vcut-enhance-*", "metrics.json"))
		if err != nil || len(matches) != 1 {
			t.Fatal(err, matches)
		}
		b, err := os.ReadFile(matches[0])
		var m struct{ Inserted, ReusedFrames, SourceFramesKept, Upscaled int }
		if err != nil || json.Unmarshal(b, &m) != nil || m.Inserted != 1 || m.ReusedFrames != 1 || m.SourceFramesKept != 2 || (op == "enhance" && m.Upscaled != 3) {
			t.Fatalf("%s: %s", op, b)
		}
		csv = dest + ".curve.csv"
		b, err = os.ReadFile(csv)
		if err != nil || firstMap != nil && !slices.Equal(b, firstMap) {
			t.Fatal("changed time map", err)
		}
		firstMap = b
	}
}
