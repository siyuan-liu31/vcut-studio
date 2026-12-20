package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestVideoPlan(t *testing.T) {
	dir := t.TempDir()
	args := []string{"subtitles", "go.mod", filepath.Join(dir, "out.mp4")}
	o, _, e := videoPlan(args)
	if e != nil || o.Run || o.Tracks != "drop" || o.Method != "auto" || o.SampleFPS != 4 {
		t.Fatal(e, o)
	}
	for _, opts := range [][]string{{"--end", "1"}, {"--protect", "0,0,20,20"}, {"--roi", "0,0,20,20", "--mask", "box", "--method", "spatial", "--run"}} {
		o, _, e = videoPlan(append(args, opts...))
		if e != nil || o.Tracks != "keep" {
			t.Fatal(opts, o, e)
		}
	}
	for _, opts := range [][]string{{"--roi", "0,1,2,-2"}, {"--start", "nan"}, {"--end", "+Inf"}, {"--method", "xx"}, {"--mask", "box"}, {"--start", "2", "--end", "1"}, {"--sample-fps", "0"}, {"--roi", "1,2,3,40000000000000"}} {
		if _, _, e := videoPlan(append(args, opts...)); e == nil {
			t.Fatal(opts)
		}
	}
	args[0] = "watermark"
	if o, _, e := videoPlan(args); e != nil || o.Tracks != "keep" {
		t.Fatal(o, e)
	}
	if e := os.WriteFile(args[2], []byte("keep"), 0600); e != nil {
		t.Fatal(e)
	}
	if _, _, e := videoPlan(args); e == nil {
		t.Fatal("accepted overwrite")
	}
}

func TestRepairGuardOptions(t *testing.T) {
	a := []string{"subtitles", "go.mod", filepath.Join(t.TempDir(), "out.mkv")}
	for _, args := range [][]string{{"--cuts", "0"}, {"--cuts", "3,2"}, {"--cuts", "1,1"}, {"--flow", "wrong"}, {"--flow", "off", "--method", "temporal"}, {"--flow", "raft", "--method", "lama"}} {
		if _, _, err := videoPlan(append(a, args...)); err == nil {
			t.Fatal("accepted", args)
		}
	}
	cfg, _, err := videoPlan(append(a, "--cuts", "2,40", "--flow", "classic"))
	if err != nil || len(cfg.Cuts) != 2 || cfg.Cuts[1] != 40 || cfg.Flow != "classic" {
		t.Fatal(cfg, err)
	}
}

func TestRepairModelSelection(t *testing.T) {
	a := []string{"subtitles", "go.mod", filepath.Join(t.TempDir(), "out.mp4")}
	for _, name := range []string{"auto", "base", "lama", "sttn-det", "sttn-auto"} {
		opt, _, err := videoPlan(append(a, "--model", name))
		if err != nil || opt.Model != name || opt.Run || name == "lama" && opt.Method != "lama" {
			t.Fatal(opt, err)
		}
	}
	opt, _, err := videoPlan(a)
	if err != nil || opt.Model != "auto" || opt.LowMemory {
		t.Fatal(opt, err)
	}
	if small, _, e := videoPlan(append(a, "--low-memory")); e != nil || !small.LowMemory {
		t.Fatal(small, e)
	}
	for _, bad := range [][]string{{"--model", "foo"}, {"--model", "sttn-det", "--flow", "off"}, {"--model", "sttn-auto", "--method", "temporal"}, {"--model", "lama", "--method", "spatial"}, {"--model", "sttn-det", "--flow", "raft"}} {
		if _, _, e := videoPlan(append(a, bad...)); e == nil {
			t.Fatal("accepted", bad)
		}
	}
	a[0] = "watermark"
	if _, _, e := videoPlan(append(a, "--model", "sttn-auto")); e == nil {
		t.Fatal("auto network on watermark")
	}
	if _, _, e := videoPlan(append(a, "--model", "sttn-det")); e != nil {
		t.Fatal(e)
	}
}
