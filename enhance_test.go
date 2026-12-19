package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUpscalePreset(t *testing.T) {
	const preset = `{"settings":{"enhance":{"active":true,"model":"prob-4","videoType":1,"auto":1,"focusFixLevel":"Off","addNoise":0,"compress":11,"deblur":4,"dehalo":2,"denoise":3,"detail":12,"recoverOriginalDetailValue":30,"sharpen":-4},"output":{"outSizeMethod":7,"active":true,"cropToFit":false,"lockAspectRatio":true,"outputPAR":0},"grain":{"active":false}},"outputSettings":{"active":true,"encoderId":"h264-high-osx-dynamic","extension":"mp4","dynamicCompressionLevel":"High"}}`
	root := t.TempDir()
	t.Setenv("VCUT_TOPAZ_DIR", root)
	dir := filepath.Join(root, "Resources", "presets")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "test preset.json")
	for _, p := range []string{preset, strings.Replace(preset, "prob-4", "other", 1), strings.Replace(preset, "false}}", "true}}", 1), strings.Replace(preset, "11,", "120,", 1)} {
		if e := os.WriteFile(file, []byte(p), 0600); e != nil {
			t.Fatal(e)
		}
		plan, e := topazPlan("test preset", clipStats{Width: 1920, Height: 1080})
		if p != preset {
			if e == nil {
				t.Fatalf("accepted unsupported preset %s", p)
			}
			continue
		}
		if e != nil {
			t.Fatal(e)
		}
		for _, flag := range []string{"model=prob-4", "w=3840:h=2160", "download=0", "blur=-0.04:compression=0.11", "preblur=0.04:noise=0.03:details=0.12:halo=0.02", "blend=0.3"} {
			if !strings.Contains(plan.filter(), flag) {
				t.Fatal(plan.filter())
			}
		}
		if _, e := topazPlan(file, clipStats{Width: 1080, Height: 1920}); e == nil {
			t.Fatal("portrait accepted")
		}
	}
}

func TestOLSIsolation(t *testing.T) {
	dir := t.TempDir()
	ini := filepath.Join(dir, "source.ini")
	job := filepath.Join(dir, "job.ini")
	const preset = `[General]
gui_inputs=private
after_mission=1
output_dir=private
input_fps=25
use_clear_inputs=true
vfi_algo=rife
vfi_model=some_model
use_sr=false
is_render_slow_motion=false
target_fps=60
remove_dup_mode=8
`
	for _, p := range []string{preset, preset + "decode_customized=abc", preset + "use_sr=true", strings.Replace(preset, "some_model", "../a", 1), strings.Replace(preset, "60", "NaN", 1), preset + "is_crop=true"} {
		if e := os.WriteFile(ini, []byte(p), 0600); e != nil {
			t.Fatal(e)
		}
		c, e := readSVFI(ini)
		if p != preset {
			if e == nil {
				t.Fatal(p)
			}
			continue
		}
		if e != nil {
			t.Fatal(e)
		}
		if e = writeJob(c, job, dir, 30); e != nil {
			t.Fatal(e)
		}
		got, e := readSVFI(job)
		if e != nil || got["input_fps"] != "30" || got["output_dir"] != dir || got["use_clear_inputs"] != "false" || got["after_mission"] != "0" || got["remove_dup_mode"] != "8" {
			t.Fatal(got, e)
		}
		data, _ := os.ReadFile(job)
		src, _ := os.ReadFile(ini)
		if strings.Contains(string(data), "private") || string(src) != preset {
			t.Fatal("preset leak or mutation")
		}
	}
}

func TestEnhancedOutput(t *testing.T) {
	good := clipStats{Width: 3840, Height: 2160, Frames: 300, FPS: 60, Seconds: 5}
	if good.verify(3840, 2160, 60, 5) != nil || rate("30000/1001") != 30000.0/1001 || rate("1/0") != 0 {
		t.Fatal(good)
	}
	for i := 0; i < 5; i++ {
		bad := good
		switch i {
		case 0:
			bad.Frames--
		case 1:
			bad.FPS = 30
		case 2:
			bad.Seconds = 4.95
		case 3:
			bad.Audio = true
		case 4:
			bad.Width = 1920
		}
		if bad.verify(3840, 2160, 60, 5) == nil {
			t.Fatal(bad)
		}
	}
	file := filepath.Join(t.TempDir(), "exists.mp4")
	if e := os.WriteFile(file, []byte("keep"), 0600); e != nil {
		t.Fatal(e)
	}
	if cli([]string{"enhance", file, file, "--run"}) != 2 {
		t.Fatal("overwrite allowed")
	}
	if cli([]string{"upscale", file, file + "2.mp4", "--svfi-preset", "bad"}) != 2 {
		t.Fatal("wrong preset")
	}
	t.Setenv("VCUT_TOPAZ_DIR", t.TempDir())
	t.Setenv("VCUT_SVFI_ROOT", t.TempDir())
	m := missing("enhance")
	if m["topaz"] == nil || m["svfi"] == nil {
		t.Fatal(m)
	}
}

func TestSVFINotices(t *testing.T) {
	log := filepath.Join(t.TempDir(), "svfi.log")
	data := "Color Space is unknown" + strings.Repeat("progress", 4096) + "Commercial Use of SVFI's Output is Strictly PROHIBITED"
	if e := os.WriteFile(log, []byte(data), 0600); e != nil {
		t.Fatal(e)
	}
	details := M{}
	svfiNotices(log, details)
	if !strings.Contains(str(details["notice"]), "禁止商用") || details["colorWarning"] == nil {
		t.Fatal(details)
	}
}
