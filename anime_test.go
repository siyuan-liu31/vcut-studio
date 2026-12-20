package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestAnimeWorkflow(t *testing.T) {
	for _, tt := range []struct {
		style, strength                 string
		src                             clipStats
		activeW, activeH, alpha, frames int
		fps                             string
		stages                          []string
	}{
		{"3d", "", clipStats{Width: 752, Height: 560, FPS: 24, Seconds: 1}, 2900, 2160, 70, 60, "60", []string{"RIFE 4.26", "AnimeVideo V3", "center pad"}},
		{"2d", "", clipStats{Width: 1280, Height: 720, FPS: 24000.0 / 1001, Seconds: 0.75075}, 3840, 2160, 100, 45, "60000/1001", []string{"RIFE 4.26", "AnimeVideo V3"}},
		{"unknown", "", clipStats{Width: 640, Height: 360, FPS: 8, Seconds: 0.75}, 3840, 2160, 70, 45, "60", []string{"RIFE 4.26", "AnimeVideo V3", "Lanczos to UHD"}},
		{"2d", "30", clipStats{Width: 720, Height: 1280, FPS: 60, Seconds: 1}, 2160, 3840, 30, 60, "60.000000000", []string{"AnimeVideo V3"}},
		{"3d", "0", clipStats{Width: 1920, Height: 1080, FPS: 24, Seconds: 1}, 3840, 2160, 0, 60, "60", []string{"RIFE 4.26", "Lanczos"}},
	} {
		c, e := planAnime("enhance", tt.style, tt.strength, "", tt.src)
		if e != nil || c.ContentWidth != tt.activeW || c.ContentHeight != tt.activeH || c.Width*c.Height != 3840*2160 || c.Strength != tt.alpha || c.Frames != tt.frames || rate(c.FPS) != rate(tt.fps) || !slices.Equal(c.Stages, tt.stages) {
			t.Errorf("%s: %+v %v", tt.style, c, e)
		}
	}
}

func TestAnimeSingleStageAndFlags(t *testing.T) {
	src := clipStats{Width: 640, Height: 360, FPS: 24, Seconds: 1}
	i, err := planAnime("interpolate", "2d", "", "48", src)
	if err != nil || i.Width != 640 || i.Height != 360 || i.Frames != 48 || !slices.Equal(i.Stages, []string{"RIFE 4.26"}) {
		t.Fatal(i, err)
	}
	u, err := planAnime("upscale", "unknown", "", "", src)
	if err != nil || u.Frames != 24 || u.Width != 3840 || u.Height != 2160 || slices.Contains(u.Stages, "RIFE 4.26") {
		t.Fatal(u, err)
	}
	for _, bad := range []string{"NaN", "Inf", "24", "-1", "30/0", "241", "30.5/1", "6e1", "60/1/1"} {
		if _, err := planAnime("interpolate", "unknown", "", bad, src); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
	for _, bad := range []string{"-1", "101", "1.2", "none"} {
		if _, err := planAnime("enhance", "2d", bad, "", src); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
}

func TestAnimePreflight(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VCUT_ANIME_HOME", home)
	t.Setenv("VCUT_ANIME_PYTHON", "relative/python")
	if animePython() != "relative/python" {
		t.Fatal("interpreter override ignored")
	}
	if ok, hint := animeCheck("enhance"); ok || !strings.Contains(hint, "VCUT_ANIME_PYTHON") {
		t.Fatal("untrusted runtime accepted", hint)
	}
	t.Setenv("VCUT_ANIME_PYTHON", "")
	if ok, _ := animeCheck("enhance"); ok {
		t.Fatal("missing runtime accepted")
	}
	for _, x := range []string{"ffmpeg", "ffprobe"} {
		if _, e := exec.LookPath(x); e != nil {
			t.Skip(x)
		}
	}
	file := filepath.Join(home, "input.mp4")
	if err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "color=blue:s=64x64:r=24:d=1", "-c:v", "mpeg4", file).Run(); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(home, "preview.mp4")
	for _, a := range [][]string{
		{"enhance", file, dest, "--engine", "anime", "--topaz-preset", "x"},
		{"upscale", file, dest, "--engine", "anime", "--fps", "60"},
		{"interpolate", file, dest, "--engine", "anime", "--strength", "70"},
		{"enhance", file, dest, "--style", "3d"},
	} {
		if cli(a) != 2 {
			t.Fatal(a)
		}
	}
	if cli([]string{"enhance", file, dest, "--engine", "anime", "--style", "3d"}) != 9 {
		t.Fatal("expected E_DEP")
	}
	if _, err := os.Stat(dest); !os.IsNotExist(err) {
		t.Fatal("dry run created output")
	}
	if cli([]string{"enhance", file, file, "--engine", "anime", "--run"}) != 2 {
		t.Fatal("accepted overwrite")
	}

	audio := filepath.Join(home, "with-audio.mp4")
	if err := exec.Command("ffmpeg", "-v", "error", "-i", file, "-f", "lavfi", "-i", "anullsrc=r=44100:cl=mono", "-t", "1", "-c:v", "copy", "-c:a", "aac", audio).Run(); err != nil {
		t.Fatal(err)
	}
	args := []string{"enhance", audio, dest, "--engine", "anime"}
	if cli(args) != 2 || cli(append(args, "--mute")) != 9 {
		t.Fatal("expected explicit consent before model preflight")
	}
}
