package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
)

func TestSignedMotion(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c.csv")
	if err := os.WriteFile(path, []byte("output_frame,source_seconds\n0,0\n10,.8\n18,.5\n20,.5\n25,.1\n50,.9\n"), 0600); err != nil {
		t.Fatal(err)
	}
	points, err := readTimeMap(path, "", 1, true)
	if err != nil {
		t.Fatal(err)
	}
	pos := sampleAnchors(points)
	for i, k := range points {
		if pos[k.frame] != k.seconds {
			t.Fatal(i)
		}
		if i == 0 {
			continue
		}
		last := points[i-1]
		for j := last.frame + 1; j <= k.frame; j++ {
			if (pos[j]-pos[j-1])*(k.seconds-last.seconds) < 0 || k.seconds == last.seconds && pos[j] != k.seconds {
				t.Fatal(j)
			}
		}
	}
	for _, key := range []string{"microwave", "pingpong", "reverse", "freeze", "punch", "spin", "whip", "push", "pull", "push-pull", "microwave+pull"} {
		for _, n := range []int{5, 6, 7, 8, 49} {
			p, e := readMotion(key, n, 59)
			if e != nil || len(p.camera()) != n {
				t.Fatal(key, n, e)
			}
			s := p.Time.sample(n, 0, 0)
			if n == 49 && key == "microwave+pull" && (s[18] != 38 || s[30] != 24 || s[48] != 58 || p.camera()[48].Zoom != 1) {
				t.Fatal(s, p.camera()[48])
			}
			if key == "freeze" && n == 49 && s[18] != s[29] {
				t.Fatal("freeze")
			}
		}
	}
}
func TestCameraTracks(t *testing.T) {
	path := filepath.Join(t.TempDir(), "motion.json")
	parse := func(txt string) (motionPlan, error) {
		if err := os.WriteFile(path, []byte(txt), 0600); err != nil {
			t.Fatal(err)
		}
		return readMotion(path, 9, 59)
	}
	p, err := parse(`{"time":[[0,0],[8,58]],"lag":1,"x":[[0,0],[6,0.2]],"y":[[0,0,0.1,0.8,0.5,1],[6,0.2]],"zoom":[[0,1],[6,2]],"rotation":[[0,0],[6,-10]]}`)
	if err != nil {
		t.Fatal(err)
	}
	c := p.camera()
	if c[1].Zoom != 1 || c[4].Y <= c[4].X || c[7].Rotation != -10 || c[7].Zoom != 2 {
		t.Fatal(c)
	}
	for _, bad := range []string{`null`, `{"frames":-2}`, `{"shutter":361}`, `{"x":[[2,0],[2,0]]}`, `{"y":[[0,-2]]}`, `{"x":[[1,0,1.1,0,1,1]]}`, `{"time":[[1,0],[8,1]]}`, `{"time":[[0,0],[8,59]]}`, `{"time":[]}`, `{"track":"ghost"}`, `{"cuts":[0]}`, `{"rotation":null}`, `{"bogus":1}`, `{}{}`} {
		if _, err := parse(bad); err == nil {
			t.Error("accepted", bad)
		}
	}
}

func TestMotionEndToEnd(t *testing.T) {
	if os.Getenv("VCUT_TEST_ANIME") != "1" {
		t.Skip("offline anime environment")
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "source.mp4")
	if err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "testsrc2=s=192x128:r=24:d=1", "-c:v", "libx264", src).Run(); err != nil {
		t.Fatal(err)
	}
	report := filepath.Join(dir, "report.json")
	args := []string{"motion", "analyze", src, "--output", report}
	if cli(args) != 0 || regular(report) || cli(append(args, "--run")) != 0 || !regular(report) || cli(args) == 0 {
		t.Fatal("analysis protection")
	}
	var result struct{ Frames int }
	b, e := os.ReadFile(report)
	if e != nil || json.Unmarshal(b, &result) != nil || result.Frames != 24 {
		t.Fatal(e, result)
	}
	var csv string
	for _, name := range []string{"microwave+pull", "replay", "reverse", "freeze", "pingpong", "push-pull", "whip", "spin", "punch"} {
		out := filepath.Join(dir, name+".mp4")
		args := []string{"interpolate", src, out, "--engine", "anime", "--draft", "--fps", "60"}
		if name == "replay" {
			args = append(args, "--curve", csv, "--bidirectional")
		} else {
			args = append(args, "--motion", name, "--frames", "49")
		}
		if cli(args) != 0 || regular(out) || cli(append(args, "--run")) != 0 {
			t.Fatal(name)
		}
		stat, err := videoStats(out)
		if err != nil || stat.Frames != 49 || stat.Audio {
			t.Fatal(name, stat, err)
		}
		path := out + ".curve.csv"
		points, e := readTimeMap(path, "", 1, true)
		if e != nil || len(points) != 49 {
			t.Fatal(name, e)
		}
		if name == "microwave+pull" {
			csv = path
		}
		if name == "replay" {
			old, _ := readTimeMap(csv, "", 1, true)
			if !slices.Equal(old, points) {
				t.Fatal("replay drift")
			}
		}
	}
}
