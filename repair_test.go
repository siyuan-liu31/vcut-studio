package main

import (
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

func TestRepairInvalid(t *testing.T) {
	if repair([]string{"fill", "a", "b", "c", "--bogus"}) != 2 || repair([]string{"colors", "a"}) != 2 {
		t.Fatal("invalid args accepted")
	}
	if repairOCR("go.mod", []string{"--fps", "NaN"}) != 2 || repairOCR("go.mod", []string{"--start", "4", "--end", "3"}) != 2 {
		t.Fatal("invalid sampling accepted")
	}
	t.Setenv("VCUT_REPAIR_PYTHON", "relative")
	if ok, _ := lamaCheck(); ok {
		t.Fatal("untrusted interpreter")
	}
}
func TestRepairTags(t *testing.T) {
	for _, tool := range []string{"ffmpeg", "ffprobe"} {
		if _, e := exec.LookPath(tool); e != nil {
			t.Skip(tool)
		}
	}
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a.mkv"), filepath.Join(dir, "b.mkv")
	for _, p := range []string{a, b} {
		args := []string{"-v", "error", "-f", "lavfi", "-i", "color=blue:s=160x96:r=24:d=1", "-c:v", "ffv1"}
		if p == a {
			args = append(args, "-vf", "setparams=colorspace=bt709:color_primaries=bt709:color_trc=bt709:range=limited")
		}
		if msg, err := exec.Command("ffmpeg", append(args, p)...).CombinedOutput(); err != nil {
			t.Fatal(string(msg))
		}
	}
	same, e := compareTags(a, a)
	if e != nil || same["sameTags"] != true {
		t.Fatal(e, same)
	}
	diff, e := compareTags(a, b)
	if e != nil || diff["sameTags"] != false || obj(diff["different"])["color_transfer"] == nil {
		t.Fatal(e, diff)
	}
	if _, e := compareTags(a, dir); e == nil {
		t.Fatal("accepted directory")
	}
	if runtime.GOOS == "darwin" && os.Getenv("VCUT_TEST_REPAIR") == "1" {
		if repairOCR(a, []string{"--start", "0.25", "--end", "0.5", "--fps", "0"}) != 0 || repairOCR(a, []string{"--roi", "0,0,161,96"}) != 2 {
			t.Fatal("OCR failed")
		}
	}
}

func TestRepairModel(t *testing.T) {
	if os.Getenv("VCUT_TEST_REPAIR") != "1" {
		t.Skip("requires local LaMa")
	}
	dir := t.TempDir()
	src, m, dst := filepath.Join(dir, "src.png"), filepath.Join(dir, "mask.png"), filepath.Join(dir, "dst.png")
	im := image.NewNRGBA(image.Rect(0, 0, 121, 77))
	mask := image.NewGray(im.Bounds())
	for y := 0; y < 77; y++ {
		for x := 0; x < 121; x++ {
			im.SetNRGBA(x, y, color.NRGBA{uint8(x), uint8(y), 121, 255})
			if x > 30 && x < 60 && y > 20 && y < 41 {
				mask.SetGray(x, y, color.Gray{255})
				im.SetNRGBA(x, y, color.NRGBA{255, 255, 255, 255})
			}
		}
	}
	for n, p := range map[string]image.Image{src: im, m: mask} {
		f, err := os.Create(n)
		if err != nil {
			t.Fatal(err)
		}
		if err = png.Encode(f, p); err != nil {
			t.Fatal(err)
		}
		f.Close()
	}
	for _, mode := range []string{"plan", "run"} {
		raw, err := lamaCommand(src, m, dst, mode).Output()
		var report M
		if err != nil || json.Unmarshal(raw, &report) != nil || report["maskedPixels"] != float64(580) {
			t.Fatal(err, string(raw))
		}
		if regular(dst) != (mode == "run") {
			t.Fatal("plan/run mismatch")
		}
	}
	f, e := os.Open(dst)
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	got, e := png.Decode(f)
	if e != nil || got.Bounds() != im.Bounds() {
		t.Fatal(e)
	}
	changed := 0
	for y := 0; y < 77; y++ {
		for x := 0; x < 121; x++ {
			if color.NRGBAModel.Convert(got.At(x, y)) != im.NRGBAAt(x, y) {
				if mask.GrayAt(x, y).Y == 0 {
					t.Fatal("unmasked pixel changed")
				}
				changed++
			}
		}
	}
	if changed == 0 || lamaCommand(src, m, dst, "run").Run() == nil {
		t.Fatal("no repair or overwrote output")
	}
}
