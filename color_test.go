package main

import (
	"bytes"

	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestColorMatching(t *testing.T) {
	frame := func(r, g, b byte) colorFrame { return colorFrame{1, 1, 0, []byte{r, g, b}} }
	gray := frame(130, 130, 130)
	blue := frame(66, 114, 178)
	got, n := summarizeColor([]colorFrame{frame(0, 0, 0), blue, blue, frame(255, 255, 255)})
	if n != 2 || got != blue.stats() {
		t.Fatalf("fades biased look %+v", got)
	}
	grade := matchColor(gray.stats(), got)
	r, _, b := grade.pixel(.5, .5, .5)
	if b <= r+.1 {
		t.Fatal("missed blue shift", grade)
	}
	for _, v := range []float64{0, .05, .3, .7, 1} {
		for _, g := range []colorGrade{neutralGrade(), matchColor(got, got), {Strength: 0}} {
			x, y, z := g.pixel(v, 1-v, .5)
			if math.Abs(x-v)+math.Abs(y-1+v)+math.Abs(z-.5) > 1e-10 {
				t.Fatal("non-neutral", g, x, y, z)
			}
		}
	}
	for _, level := range []float64{0, 1} {
		x, y, z := grade.pixel(level, level, level)
		if x != level || y != level || z != level {
			t.Fatal("black/white shifted")
		}
	}
	var buf bytes.Buffer
	if e := neutralGrade().cube(&buf); e != nil {
		t.Fatal(e)
	}
	rows := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(rows) != 33*33*33+2 || rows[3] != "0.0312500 0.0000000 0.0000000" || rows[35] != "0.0000000 0.0312500 0.0000000" {
		t.Fatal("cube ordering")
	}
}
func TestColorInput(t *testing.T) {
	for _, s := range []string{"match clip", "preview clip --output x.html --reference ref --grade g", "match clip --reference ref --strength -1", "apply clip --reference ref --output out.mp4 --samples 0", "lut x --output bad.mp4", "match x --reference ref --run", "preview x --grade g --ref-range 1:2 --output x.html"} {
		if _, e := parseColor(strings.Fields(s)); e == nil {
			t.Errorf("accepted %q", s)
		}
	}
	path := filepath.Join(t.TempDir(), "bad.json")
	for _, b := range []string{"{}", `{"version":1,"strength":null}`, `{"version":1,"contrast":3}`, `{"bad":5}`} {
		if e := os.WriteFile(path, []byte(b), 0600); e != nil {
			t.Fatal(e)
		}
		if _, e := readGrade(path); e == nil {
			t.Fatal("accepted", b)
		}
	}
	g := neutralGrade()
	g.Strength = 67
	f := colorFrame{1, 1, 0, []byte{128, 128, 128}}
	p, e := colorPreview([]colorFrame{f}, nil, g, 4, nil)
	if e != nil || !bytes.Contains(p, []byte(`"strengths":[0,25,50,67,75,100]`)) {
		t.Fatal("saved strength cannot be previewed", e)
	}
}
func TestColorRoundTrip(t *testing.T) {
	for _, name := range []string{"ffmpeg", "ffprobe"} {
		if _, e := exec.LookPath(name); e != nil {
			t.Skip(name)
		}
	}
	dir := t.TempDir()
	file := func(n string) string { return filepath.Join(dir, n) }
	ff := func(args ...string) {
		t.Helper()
		b, e := exec.Command("ffmpeg", append([]string{"-nostdin", "-v", "error"}, args...)...).CombinedOutput()
		if e != nil {
			t.Fatal(e, string(b))
		}
	}
	src, ref := file("原样 4-3.mp4"), file("ref.mp4")
	ff("-f", "lavfi", "-i", "color=c=gray:s=160x120:r=24000/1001:d=0.5", "-f", "lavfi", "-i", "anullsrc=r=48000:cl=mono", "-t", "0.5", "-c:v", "mpeg4", "-c:a", "aac", src)
	ff("-f", "lavfi", "-i", "color=c=0xcc8855:s=90x160:r=8:d=1", "-f", "lavfi", "-i", "color=c=0x5588cc:s=90x160:r=8:d=1", "-filter_complex", "[0:v][1:v]concat=n=2:v=1:a=0", "-c:v", "mpeg4", ref)
	match := func(start string, run bool) (colorGrade, error) {
		args := []string{"match", src, "--static", "--reference", ref, "--ref-range", start, "--output", file("grade.json")}
		if run {
			args = append(args, "--run")
		}
		o, e := parseColor(args)
		if e != nil {
			return colorGrade{}, e
		}
		r, e := o.execute()
		if e != nil {
			return colorGrade{}, e
		}
		return r["grade"].(colorGrade), nil
	}
	warm, e := match("0:1", false)
	if e != nil || warm.Midtones.Red <= 0 || regular(file("grade.json")) {
		t.Fatal("warm dry-run", warm, e)
	}
	if _, e = match("2:1", false); e == nil {
		t.Fatal("bad interval")
	}
	cool, e := match("1:2", true)
	if e != nil || cool.Midtones.Blue <= 0 {
		t.Fatal("cool reference", cool, e)
	}
	saved, e := readGrade(file("grade.json"))
	if e != nil || saved != cool {
		t.Fatal(e)
	}
	for _, tt := range [][3]string{{"lut", "grade.json", "look.cube"}, {"preview", "原样 4-3.mp4", "index.html"}, {"apply", "原样 4-3.mp4", "out.mp4"}} {
		args := []string{tt[0], file(tt[1]), "--output", file(tt[2]), "--run"}
		if tt[0] != "lut" {
			args = append(args, "--grade", file("grade.json"))
		}
		o, e := parseColor(args)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = o.execute(); e != nil {
			t.Fatal(tt[0], e)
		}
		if _, e = parseColor(args); e == nil {
			t.Fatal("overwrite accepted")
		}
	}
	stats, e := openColorSource(file("out.mp4"), "", false)
	if e != nil || !stats.info.Audio || stats.info.Width != 160 || stats.info.Height != 120 || stats.info.Frames != 12 {
		t.Fatal(stats, e)
	}
	frames, e := stats.sample(3, 160)
	if e != nil {
		t.Fatal(e)
	}
	s, _ := summarizeColor(frames)
	if s.Bands[1].Blue <= s.Bands[1].Red+.05 {
		t.Fatal("output not graded", s)
	}
	b, e := os.ReadFile(file("index.html"))
	if e != nil || bytes.Contains(b, []byte(dir)) || bytes.Contains(b, []byte("/*SHOT_DATA*/")) {
		t.Fatal("invalid preview")
	}
}
