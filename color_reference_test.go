package main

import (
	"encoding/json"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestColorFullScan(t *testing.T) {
	for _, bin := range []string{"ffmpeg", "ffprobe"} {
		if _, e := exec.LookPath(bin); e != nil {
			t.Skip(bin)
		}
	}
	dir := t.TempDir()
	path := func(s string) string { return filepath.Join(dir, s) }
	src := path("reference.mp4")
	b, e := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "testsrc2=s=144x80:r=24:d=2", "-c:v", "libx264", src).CombinedOutput()
	if e != nil {
		t.Fatal(e, string(b))
	}
	for _, bad := range []string{"match x --stage 1 --reference z --static", "match x --stage 0 --reference z", "match x --stage 3 --reference z", "apply x --stage 1 --grade x --output out.mp4"} {
		if _, err := parseColor(strings.Fields(bad)); err == nil {
			t.Fatal(bad)
		}
	}
	run := func(args ...string) M {
		t.Helper()
		o, e := parseColor(args)
		if e != nil {
			t.Fatal(e)
		}
		r, e := o.execute()
		if e != nil {
			t.Fatal(e)
		}
		return r
	}
	one := run("match", src, "--reference", src, "--stage", "1", "--samples", "1")
	if one["reference"].(M)["samples"] != 48 || one["grade"].(adaptiveRecipe).Style.Stage != 1 {
		t.Fatal("reference decimated")
	}
	two := run("match", src, "--reference", src, "--ref-range", "0.5:1.5", "--output", path("p.json"), "--run")
	if two["reference"].(M)["samples"] != 24 || two["grade"].(adaptiveRecipe).Style.Stage != 2 {
		t.Fatal("incorrect reference range")
	}
	r := run("apply", src, "--grade", path("p.json"), "--output", path("graded.mp4"), "--run")
	if r["adaptive"].(M)["frames"] != 48 {
		t.Fatal("incorrect frames")
	}
	// Historical profiles must remain usable and retain their old matching behaviour.
	old := adaptiveRecipe{Version: 2, Strength: 90, Reference: two["grade"].(adaptiveRecipe).Reference}
	buf, _ := json.Marshal(old)
	if err := os.WriteFile(path("old.json"), buf, 0600); err != nil {
		t.Fatal(err)
	}
	if got := run("apply", src, "--grade", path("old.json"), "--output", path("old.mp4")); got["grade"].(adaptiveRecipe).Version != 2 {
		t.Fatal("changed prior recipe")
	}
}
func TestColorAnchors(t *testing.T) {
	a, b, c := uniformColor(10, 20, 60), uniformColor(169, 151, 125), uniformColor(22, 59, 242)
	obs := slices.Repeat([]colorObservation{a}, 16)
	obs[5] = c
	obs[13] = b
	idx := make([]int, len(obs))
	for i := range idx {
		idx[i] = i
	}
	ids := representativeFrames(idx, obs, 10)
	if len(ids) != 3 || !slices.Contains(ids, 5) || !slices.Contains(ids, 13) {
		t.Fatal(ids)
	}
	rec := adaptiveRecipe{Version: 3, Strength: 100, Reference: []colorStats{a.stats, b.stats, c.stats}, Style: &referenceStyle{Stage: 1, Frames: []int{0, 5, 13}, Light: []float64{.1, .05, .01}}}
	if err := rec.validate(); err != nil {
		t.Fatal(err)
	}
	if rec.matchFrame(c.stats).nearest != 13 {
		t.Fatal("incorrect nearest")
	}
	clip := slices.Repeat([]colorObservation{a}, 14)
	clip[5] = uniformColor(255, 255, 255)
	clip = append(clip, slices.Repeat([]colorObservation{b}, 12)...)
	p := makeAdaptivePlan(clip, 24, rec)
	if !slices.Equal(p.shots, []int{0, 14}) || p.flashes != 1 || p.grades[4] != p.grades[5] || !slices.Equal(p.anchors, []int{0, 5}) {
		t.Fatal(p.summary())
	}
	rec.Style.Stage = 2
	p = makeAdaptivePlan(clip, 24, rec)
	if !p.grades[3].finish.enabled || !p.grades[16].finish.enabled {
		t.Fatal("finish disabled")
	}
	if finishGraph(rec.Style, 0, 1920, 1080) != "" || textureGraph(rec.Style, 0) != "" {
		t.Fatal("strength zero still grades")
	}
	rec.Style.Hues[3] = 2
	if rec.validate() == nil {
		t.Fatal("invalid hue profile")
	}
}
func TestColorFinish(t *testing.T) {
	for _, v := range []float64{0, 30, 60, 100, 180, 212, 230, 300, 359.99} {
		r, g, b := fromHSL(v, .8, .6)
		hi, lo := max(r, g, b), min(r, g, b)
		if math.Abs(v-hueDegrees(r, g, b, hi, hi-lo)) > 1e-6 {
			t.Fatal("HSL round trip", v)
		}
	}
	g, _ := presetGrade("cool")
	g.finish = makeFinish(hueProfile{}, &referenceStyle{Stage: 2}, colorStats{}, colorStats{})
	for i := range 256 {
		x := float64(i) / 255
		r, green, b := g.pixel(x, .5, 1-x)
		for _, v := range []float64{r, green, b} {
			if v < 0 || v > 1 || math.IsNaN(v) {
				t.Fatal("gamut", v)
			}
		}
	}
}
