package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRanges(t *testing.T) {
	for _, s := range []string{"2:1", "0:NaN", "0:4.5", "0:1,", "-1:1", "0:Inf"} {
		if _, _, e := cutGraph(s, 4, true); e == nil {
			t.Fatal(s)
		}
	}
	for _, audio := range []bool{true, false} {
		g, d, e := cutGraph("2:3,0:0.5", 4, audio)
		if e != nil || d != 1.5 || strings.Contains(g, "atrim") != audio || !strings.HasPrefix(g, "[0:v:0]trim=start=2.") {
			t.Fatal(g, d, e)
		}
	}
}
func TestMissing(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	m := missing("editor", "hf", "media")
	if m["node"] != nil || m["node22"] == nil || m["ffprobe"] == nil {
		t.Fatal(m)
	}
	if len(missing("probe")) != 1 {
		t.Fatal("optional integrations required")
	}
}
func TestFindRoutes(t *testing.T) {
	c, s, e := findCmd([]string{"回头", "--limit", "3"})
	if e != nil || s != "clips" || !strings.Contains(strings.Join(c.Args, " "), "manjian.search --limit 3 回头") {
		t.Fatal(c, s, e)
	}
	c, s, e = findCmd([]string{"--similar", "42"})
	if e != nil || s != "clips" || !strings.Contains(strings.Join(c.Args, " "), "manjian.similar") {
		t.Fatal(c, s, e)
	}
	for _, a := range [][]string{{"--source", "quark"}, {"--build-index"}, {"--limit", "0"}, {"--source", "asset", "--library", filepath.Join(t.TempDir(), "missing")}, {"--source", "quark", "--source", "clips", "topic"}, {"--source", "unknown"}, {"--similar", "--build-index"}} {
		if _, _, e := findCmd(a); e == nil {
			t.Fatal(a)
		}
	}
}
func TestQuark(t *testing.T) {
	t.Setenv("VCUT_QUARK_SESSION_INPUT", "")
	cmd, src, e := findCmd([]string{"片头", "--source", "quark", "--type", "video", "--parent", "folder"})
	args := strings.Join(cmd.Args, " ")
	if e != nil || src != "quark" || !strings.Contains(args, "search --keyword 片头") || strings.Contains(args, "--session-input") || !strings.Contains(args, "--parent-fid folder") {
		t.Fatal(args)
	}
	b := []byte(`{"type":"progress"}
{"type":"result","code":0,"data":{"total":2,"file_list":[{"fid":"ID","filename":"a.mp4","secret":"x"},{"filename":"b"}]},"notice":{"text":"text"}}
{"type":"artifact","data":{"count":2,"file_path":"result.jsonl"}}`)
	r, e := quarkResults(b, 1)
	if e != nil || len(r["items"].([]M)) != 1 || r["items"].([]M)[0]["secret"] != nil || obj(r["notice"])["text"] != "text" || obj(r["artifact"])["count"] != float64(2) {
		t.Fatal(e, r)
	}
	r, e = quarkResults([]byte(`{"type":"result","code":401,"msg":"login","notice":{"text":"LOGIN"}}`), 2)
	if e == nil || obj(r["notice"])["text"] != "LOGIN" {
		t.Fatal(r, e)
	}
}
func TestClips(t *testing.T) {
	r, e := localResults([]byte(`{"total":1,"results":[{"id":"c","path":"local.mp4","start":"00:05","end":"00:09","seconds":4}]}`), "clips")
	if e != nil {
		t.Fatal(e)
	}
	x := r["items"].([]M)[0]
	if x["start"] != nil || x["path"] != "local.mp4" {
		t.Fatal(x)
	}
	r, e = localResults([]byte(`{"ok":true,"data":{"items":[{"id":"a","segment":{"source_id":"b","start_us":200,"end_us":500}}]}}`), "asset")
	if e != nil || obj(r["items"].([]M)[0]["sourceRange"])["source_id"] != "b" {
		t.Fatal(r, e)
	}
}
func TestManjianMissing(t *testing.T) {
	t.Setenv("VCUT_MANJIAN_HOME", t.TempDir())
	if ok, _ := requirement("manjian"); ok {
		t.Fatal("missing code")
	}
	if _, e := os.Stat(filepath.Join(clipHome(), "manjian")); !os.IsNotExist(e) {
		t.Fatal("created directory")
	}
}
