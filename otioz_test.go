package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func timelineTestHome(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, k := range []string{"HOME", "USERPROFILE", "AppData", "XDG_CONFIG_HOME", "VCUT_CONNECTOR_DIR"} {
		t.Setenv(k, dir)
	}
	return dir
}
func tlFixture(t *testing.T, path, data string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}
func TestTimelineEditorRouting(t *testing.T) {
	for _, test := range []struct {
		jy, cc bool
		want   string
	}{
		{false, false, "local"}, {true, false, "jianying"}, {false, true, "capcut"}, {true, true, "choose"},
	} {
		t.Run(test.want, func(t *testing.T) {
			dir := timelineTestHome(t)
			if test.jy {
				tlFixture(t, filepath.Join(dir, "bin", "jianying-mcp.cjs"), "stub")
			}
			if test.cc {
				p, e := ccPath()
				if e != nil {
					t.Fatal(e)
				}
				tlFixture(t, p, "stub")
			}
			s, e := editorStatus()
			if e != nil || s["selected"] != test.want {
				t.Fatal(s, e)
			}
			k, _, e := timelineTarget("proof")
			if test.want == "choose" && e == nil || test.want != "choose" && (e != nil || k != test.want) {
				t.Fatal(k, e)
			}
			for name, suffix := range timelineSuffix {
				if e = saveEditor(name); e != nil {
					t.Fatal(e)
				}
				k, target, e := timelineTarget("proof")
				if e != nil || k != name || target != "proof"+suffix {
					t.Fatal(k, target, e)
				}
				if k, _, e = timelineTarget("test.otioz"); e != nil || k != "jianying" {
					t.Fatal(k, e)
				}
			}
			if saveEditor("typo") == nil {
				t.Fatal("invalid preference")
			}
			if e := saveEditor("auto"); e != nil {
				t.Fatal(e)
			}
		})
	}
}
func TestTimelineBundle(t *testing.T) {
	d := timelineTestHome(t)
	media := tlFixture(t, filepath.Join(d, "片 段.mp4"), "source")
	tlFixture(t, filepath.Join(d, "a", "片 段.mp4"), "other")
	spec := tlFixture(t, filepath.Join(d, "plan.json"), `{"name":"orbit","fps":30,"tracks":[{"kind":"Video","clips":[{"file":"片 段.mp4","in":15,"frames":60},{"file":"a/片 段.mp4","gap":15,"frames":45}]},{"kind":"Audio","clips":[{"file":"片 段.mp4","frames":150}]}]}`)
	s, e := readTimeline(spec)
	if e != nil {
		t.Fatal(e)
	}
	inspect := func(path string) (M, error) { return M{"duration": "5", "video": M{}, "audio": "aac"}, nil }
	b, e := planOTIO(s, inspect)
	if e != nil || s.frames != 150 || s.clips != 3 || len(b.sources) != 2 {
		t.Fatal(s, e)
	}
	if _, err := s.localRender(b); err == nil {
		t.Fatal("missing dimensions")
	}
	if _, err := planOTIO(s, func(string) (M, error) {
		return M{"duration": "5", "videoDuration": "2", "video": M{}, "audio": "aac"}, nil
	}); err == nil || !strings.Contains(err.Error(), "60 帧") {
		t.Fatal("video shorter than container", err)
	}
	dst := filepath.Join(d, "output.otioz")
	if e = b.write(dst); e != nil {
		t.Fatal(e)
	}
	if e = b.write(dst); e == nil {
		t.Fatal("overwrote destination")
	}
	z, e := zip.OpenReader(dst)
	if e != nil {
		t.Fatal(e)
	}
	defer z.Close()
	if len(z.File) != 4 {
		t.Fatal(z.File)
	}
	for _, entry := range z.File {
		f, e := entry.Open()
		if e != nil {
			t.Fatal(e)
		}
		raw, e := io.ReadAll(f)
		f.Close()
		if e != nil {
			t.Fatal(e)
		}
		switch entry.Name {
		case "content.otio":
			var doc M
			if bytes.Contains(raw, []byte(d)) || json.Unmarshal(raw, &doc) != nil {
				t.Fatal("invalid or nonportable")
			}
			v := asList(obj(asList(obj(doc["tracks"])["children"])[0])["children"])
			if len(v) != 3 || obj(v[1])["OTIO_SCHEMA"] != "Gap.1" || obj(obj(obj(v[0])["source_range"])["start_time"])["value"] != float64(15) {
				t.Fatal(v)
			}
		case "version.txt":
			if string(raw) != "1.0.0" {
				t.Fatal(string(raw))
			}
		case "media/clip0001.mp4":
			if string(raw) != "source" {
				t.Fatal("source")
			}
		case "media/clip0002.mp4":
			if string(raw) != "other" {
				t.Fatal("collision")
			}
		default:
			t.Fatal(entry.Name)
		}
	}
	tlFixture(t, media, "changed source")
	if e = b.write(dst + "-new"); e == nil || regular(dst+"-new") {
		t.Fatal("stale material accepted")
	}
	s.Tracks[1].Clips[0].In = 1
	if _, e = planOTIO(s, inspect); e == nil {
		t.Fatal("overrun")
	}
}
func TestTimelineCapcutOffline(t *testing.T) {
	d := timelineTestHome(t)
	t.Setenv("PATH", d)
	var entries []string
	for range 30 {
		entries = append(entries, `{"source":"vid://test123","frames":1}`)
	}
	path := tlFixture(t, filepath.Join(d, "cloud.json"), `{"name":"test","width":1920,"height":1080,"fps":30,"tracks":[{"kind":"Video","clips":[`+strings.Join(entries, ",")+`]}]}`)
	dest := filepath.Join(d, "test.stdraft.json")
	a := []string{"timeline", "export", path, dest}
	if cli(a) != 0 || regular(dest) {
		t.Fatal("preflight wrote a file")
	}
	if cli(append(a, "--run")) != 0 || cli(append(a, "--run")) == 0 {
		t.Fatal("create or overwrite")
	}
	var r M
	data, e := os.ReadFile(dest)
	if e != nil || json.Unmarshal(data, &r) != nil || bytes.Contains(data, []byte(d)) {
		t.Fatal(e)
	}
	var ms float64
	for _, x := range asList(r["segments"])[1:] {
		timing := obj(obj(x)["timeline"])
		if timing["start.ms"] != ms {
			t.Fatal(timing, ms)
		}
		ms += timing["duration.ms"].(float64)
	}
	if ms != 1000 {
		t.Fatal(ms)
	}
	s, _ := readTimeline(path)
	s.Tracks[0].Clips[0].Source = "/local/path"
	if _, e = s.stdraft(); e == nil {
		t.Fatal("local path in cloud draft")
	}
}
func TestTimelineInvalid(t *testing.T) {
	d := timelineTestHome(t)
	for _, v := range []string{`{"name":"x","fps":30,"tracks":[]}`, `{"name":"x","fps":0}`, `{"name":"x","fps":30,"tracks":[{"kind":"Video","clips":[{"frames":-1}]}]}`, `{"name":"x","fps":30,"tracks":[{"kind":"Audio","clips":[{"frames":1,"speed":2}]}]}`, `{}{}`} {
		if _, e := readTimeline(tlFixture(t, filepath.Join(d, "test.json"), v)); e == nil {
			t.Fatal(v)
		}
	}
}
func TestTimelineLocalAndOTIOZ(t *testing.T) {
	for _, bin := range []string{"ffmpeg", "ffprobe"} {
		if _, e := exec.LookPath(bin); e != nil {
			t.Skip(bin)
		}
	}
	d := timelineTestHome(t)
	src := filepath.Join(d, "sample.mp4")
	if log, e := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "color=s=160x90:r=30:d=2", "-f", "lavfi", "-i", "anullsrc=d=2", "-c:v", "libx264", "-c:a", "aac", src).CombinedOutput(); e != nil {
		t.Fatal(e, string(log))
	}
	file := tlFixture(t, filepath.Join(d, "test.json"), `{"name":"test","fps":30,"tracks":[{"kind":"Video","clips":[{"file":"sample.mp4","in":1,"frames":14},{"file":"sample.mp4","gap":1,"frames":15}]}]}`)
	for _, name := range []string{"a.otioz", "a.mp4"} {
		dest := filepath.Join(d, name)
		if cli([]string{"timeline", "export", file, dest, "--run"}) != 0 || !regular(dest) {
			t.Fatal(dest)
		}
	}
	st, e := videoStats(filepath.Join(d, "a.mp4"))
	if e != nil || st.Frames != 30 || !st.Audio {
		t.Fatal(st, e)
	}
}
