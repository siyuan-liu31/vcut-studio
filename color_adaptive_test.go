package main

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func uniformColor(r, g, b byte) colorObservation {
	return observeColor(colorFrame{12, 8, 0, bytes.Repeat([]byte{r, g, b}, 96)})
}
func TestColorAdaptiveCuts(t *testing.T) {
	base, other, flash := uniformColor(65, 78, 85), uniformColor(230, 192, 168), uniformColor(255, 255, 255)
	a := adaptiveRecipe{Version: 2, Strength: 100, Reference: []colorStats{uniformColor(80, 110, 143).stats}}
	obs := slices.Repeat([]colorObservation{base}, 24)
	obs[9] = flash
	obs[10] = flash
	obs = append(obs, slices.Repeat([]colorObservation{other}, 16)...)
	p := makeAdaptivePlan(obs, 24, a)
	if !slices.Equal(p.shots, []int{0, 24}) || p.flashes != 2 {
		t.Fatal(p.summary())
	}
	for _, j := range []int{8, 9, 10, 11, 23} {
		if math.Abs(p.grades[j].Exposure-p.grades[0].Exposure) > 1e-7 {
			t.Fatal("flash pumping", j)
		}
	}
	if p.grades[23].Exposure <= 0 || p.grades[24].Exposure >= 0 {
		t.Fatal("cut crossed")
	}
	for i := 0; i < 40; i++ {
		v := byte(102 + i%2*9 + i)
		obs[i] = uniformColor(v, v, v)
	}
	p = makeAdaptivePlan(obs, 24, a)
	if len(p.shots) != 1 || math.Abs(p.grades[0].Exposure-p.grades[39].Exposure) < .025 {
		t.Fatal("no gradual adaptation")
	}
	for j := 1; j < len(obs); j++ {
		if math.Abs(p.grades[j].Exposure-p.grades[j-1].Exposure) > .012 {
			t.Fatal("unstable exposure", j)
		}
	}
}
func TestColorAdaptiveProtection(t *testing.T) {
	g, _ := presetGrade("cool")
	g.Exposure = -.65
	g.Contrast = 1.22
	delta := func(g colorGrade, r, b, c float64) float64 {
		x, y, z := g.pixel(r, b, c)
		return math.Abs(x-r) + math.Abs(y-b) + math.Abs(z-c)
	}
	local := g
	local.local = true
	for _, rgb := range [][3]float64{{.82, .64, .58}, {.06, .06, .06}, {.96, .97, 1}, {.90, .10, .17}} {
		x, y, z := rgb[0], rgb[1], rgb[2]
		if delta(local, x, y, z) >= delta(g, x, y, z) {
			t.Fatalf("unprotected %v", rgb)
		}
	}
	if delta(local, .4, .4, .4) < .1 {
		t.Fatal("neutral midtones overprotected")
	}
}

func TestColorAdaptiveVideo(t *testing.T) {
	for _, bin := range []string{"ffmpeg", "ffprobe"} {
		if _, e := exec.LookPath(bin); e != nil {
			t.Skip(bin)
		}
	}
	d := t.TempDir()
	f := func(s string) string { return filepath.Join(d, s) }
	clip := f("two shots.mp4")
	b, e := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "color=c=0xbb6633:s=160x120:r=24000/1001:d=0.5", "-f", "lavfi", "-i", "color=c=0x3151ae:s=160x120:r=24000/1001:d=0.5", "-f", "lavfi", "-i", "anullsrc=r=48000:cl=mono", "-filter_complex", "[0:v][1:v]concat=n=2:v=1:a=0[v]", "-map", "[v]", "-map", "2:a", "-t", "1.001", "-c:a", "aac", "-c:v", "libx264", clip).CombinedOutput()
	if e != nil {
		t.Fatal(e, string(b))
	}
	run := func(args ...string) M {
		t.Helper()
		o, e := parseColor(args)
		if e != nil {
			t.Fatal(e)
		}
		report, e := o.execute()
		if e != nil {
			t.Fatal(e)
		}
		return report
	}
	recipe := f("profile.json")
	args := []string{"match", clip, "--reference", clip, "--output", recipe}
	dry := run(args...)
	if regular(recipe) || dry["grade"].(adaptiveRecipe).Version != 3 {
		t.Fatal("dry run")
	}
	report := run(append(args, "--run")...)
	if !slices.Equal(report["adaptive"].(M)["startFrames"].([]int), []int{0, 12}) {
		t.Fatal(report["adaptive"])
	}
	if _, e := readGrade(recipe); e == nil {
		t.Fatal("dynamic LUT")
	}
	run("preview", clip, "--grade", recipe, "--output", f("p.html"), "--run")
	data, _ := os.ReadFile(f("p.html"))
	if !bytes.Contains(data, []byte(`"version":3`)) {
		t.Fatal("static preview")
	}
	run("apply", clip, "--grade", recipe, "--strength", "0", "--output", f("out.mp4"), "--run")
	s, e := openColorSource(clip, "", false)
	if e != nil {
		t.Fatal(e)
	}
	out, e := openColorSource(f("out.mp4"), "", false)
	if e != nil || !out.info.Audio || out.info.Frames != 24 {
		t.Fatal(e, out.info)
	}
	compare := func(s colorSource, n int) []colorFrame {
		a, e := s.sample(n, 160)
		if e != nil {
			t.Fatal(e)
		}
		return a
	}
	a, b2 := compare(s, 24), compare(out, 24)
	for j := range a {
		for ch := range 3 {
			if math.Abs(float64(a[j].rgb[ch])-float64(b2[j].rgb[ch])) > 6 {
				t.Fatalf("identity channel drift at %d: %v vs %v", j, a[j].rgb[:3], b2[j].rgb[:3])
			}
		}
	}
	// Alternate grades without changing the source. Any stale lookup table
	// or one-frame shift must be visible on the very first changed frame.
	p := &adaptivePlan{fps: s.info.FPS}
	for i := range 24 {
		g := neutralGrade()
		g.Exposure = float64((i%2)*2 - 1)
		p.grades = append(p.grades, g)
	}
	if _, e = s.render(f("timing.mp4"), neutralGrade(), true, 3, p); e != nil {
		t.Fatal(e)
	}
	timed, e := openColorSource(f("timing.mp4"), "", false)
	if e != nil {
		t.Fatal(e)
	}
	for i, fr := range compare(timed, 24) {
		if (fr.stats().Luma > a[i].stats().Luma) != (i%2 == 1) {
			t.Fatalf("table out of sync %d", i)
		}
	}
	bad, _ := json.Marshal(report["grade"])
	for _, text := range []string{strings.Replace(string(bad), `"version":3`, `"version":4`, 1), strings.Replace(string(bad), `"strength":100`, `"strength":101`, 1), `{"version":2,"strength":21,"reference":[{}]}`} {
		if e = os.WriteFile(f("bad.json"), []byte(text), 0600); e != nil {
			t.Fatal(e)
		}
		if _, _, e := readRecipe(f("bad.json")); e == nil {
			t.Fatal("malformed recipe")
		}
	}
}
