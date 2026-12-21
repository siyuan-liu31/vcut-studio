package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func must(t *testing.T, s string) plan {
	t.Helper()
	p, e := parse(strings.Fields(s))
	if e != nil {
		t.Fatal(e)
	}
	return p
}
func TestInvalid(t *testing.T) {
	for _, s := range []string{"export p --kind typo --confirm", "export p --resolution 1P", "export p --fps 0", "task wait", "ai edit --text x", "project list --limit 51", "ai create --text x --submit=false", "hub edit a --text x --file missing", "task cancel t --confirm --confirm", "preview x --confirm"} {
		if _, e := parse(strings.Fields(s)); e == nil {
			t.Error(s)
		}
	}
}
func TestDry(t *testing.T) {
	for _, s := range []string{"project create", "task cancel a", "ai create --text x", "hub edit p --text x", "export p", "export w --kind hub"} {
		if !must(t, s).dry {
			t.Error(s)
		}
	}
}
func TestRoundTrip(t *testing.T) {
	for _, kind := range []string{"editor", "hub"} {
		p := must(t, "task wait A --kind "+kind)
		i := 0
		out, code := execute(t.Context(), p, func(_ context.Context, tool string, a M) (M, error) {
			i++
			if tool != "get_task" || a["taskId"] != "A" || i > 2 {
				t.Fatal(tool, a)
			}
			if i == 2 {
				if a["cursor"] != 2 || a["syncToken"] != "abc" {
					t.Fatal(a)
				}
				return M{"status": "completed", "logs": "hidden", "answer": "ok"}, nil
			}
			next := M{"kind": kind, "taskId": "A", "cursor": 2, "syncToken": "abc"}
			h := M{"tool": "get_task", "arguments": next, "pollAfterMs": 1}
			if kind == "hub" {
				h = M{"nextTool": "get_task", "nextArguments": next, "pollAfterMs": 1}
			}
			return M{"status": "running", "heartbeat": h}, nil
		})
		if code != 0 || out["answer"] != "ok" || out["logs"] != nil || i != 2 {
			t.Fatal(out)
		}
	}
}
func TestStop(t *testing.T) {
	for _, r := range []M{{"status": "waiting_user"}, {"cardPresentation": M{}}, {"status": "unknown"}, {"code": "failure", "isError": true}, {"taskId": "bad"}, {"resumeAction": M{}}, {"heartbeat": M{"tool": "submit_task", "pollAfterMs": 1, "arguments": M{}}}, {"heartbeat": M{"tool": "get_task", "arguments": M{"taskId": "other", "kind": "editor"}, "pollAfterMs": 1}}, {"heartbeat": M{"tool": "get_task", "arguments": M{"taskId": "A", "kind": "editor"}, "pollAfterMs": 5000}}} {
		p := must(t, "task wait A --timeout 5ms")
		n := 0
		out, code := execute(t.Context(), p, func(context.Context, string, M) (M, error) { n++; return r, nil })
		if code == 0 || n != 1 || obj(out["mcp"])["tool"] != "get_task" {
			t.Fatal(out)
		}
	}
}
func TestUncertainWrite(t *testing.T) {
	p := must(t, "ai edit p --text x --submit")
	out, c := execute(t.Context(), p, func(context.Context, string, M) (M, error) { return nil, errors.New("unknown") })
	if c != 5 || obj(out["mcp"])["tool"] != "get_jianying_state" || out["requestId"] == nil {
		t.Fatal(out)
	}
}
func TestExport(t *testing.T) {
	p := must(t, "export P --confirm --fps 23.976 --request-id abc")
	if p.args["frameRate"] != 23.976 {
		t.Fatal(p)
	}
	path := filepath.Join(t.TempDir(), "file.mp4")
	n := 0
	fake := func(_ context.Context, _ string, args M) (M, error) {
		n++
		if args["requestId"] != "abc" {
			t.Fatal(args)
		}
		if n == 1 {
			return M{"status": "running", "heartbeat": M{"tool": "export_video", "arguments": p.args, "pollAfterMs": 1}}, nil
		}
		return M{"status": "completed", "videoPath": path}, nil
	}
	if _, c := execute(t.Context(), p, fake); c != 6 || n != 2 {
		t.Fatal(c)
	}
	os.WriteFile(path, []byte("file"), 0600)
	if _, c := execute(t.Context(), p, fake); c != 0 {
		t.Fatal(c)
	}
}
func TestHubExport(t *testing.T) {
	p := must(t, "export W --kind hub --confirm --video V")
	if p.args["confirmed"] != nil || p.args["requestId"] != nil || p.args["projectId"] != nil {
		t.Fatal(p)
	}
	h := M{"tool": "export_video", "pollAfterMs": 1, "arguments": M{"workspaceId": "W", "videoId": "V", "exportJobId": "J"}}
	if tool, _, _ := poll(p, M{}, M{"heartbeat": h}); tool == "" {
		t.Fatal("job")
	}
	if tool, _, _ := poll(p, M{"exportJobId": "A"}, M{"heartbeat": h}); tool != "" {
		t.Fatal("changed job")
	}
}
func TestVideo(t *testing.T) {
	p := M{"model": "Seedance 2.5", "count": 2, "modeType": "mixed2video", "settings": M{"duration": 5, "resolution": "480p"}, "videoList": []any{}}
	n := M{"nodeType": "video", "nodeKey": "A", "data": M{"params": p}}
	f := videoFlags{project: "P", model: "Seedance 2.5", refs: "none", credits: 100}
	o, b := f.check(n)
	if b != nil || o["totalCredits"] != 200.0 {
		t.Fatal(o, b)
	}
	f.submit = true
	f.signature = str(o["check"])
	if _, b = f.check(n); b != nil {
		t.Fatal(b)
	}
	p["videoList"] = []any{"V"}
	obj(p["settings"])["resolution"] = "720p"
	f.credits = 101
	_, b = f.check(n)
	for _, v := range []string{"approve_video", "approve_resolution", "approve_cost", "check_again"} {
		if !slices.Contains(b, v) {
			t.Error(v, b)
		}
	}
}
func TestSkill(t *testing.T) {
	t.Setenv("CODEX_HOME", t.TempDir())
	if _, e := syncSkill(true); e != nil {
		t.Fatal(e)
	}
	for _, name := range []string{"SKILL.md", "SKILL.zh-CN.md", "agents/openai.yaml"} {
		path := filepath.Join(skillDir(), name)
		got, err := os.ReadFile(path)
		want, readErr := assets.ReadFile("skills/vcut/" + name)
		if err != nil || readErr != nil || len(got) == 0 || string(got) != string(want) {
			t.Fatalf("wrong installed file %s", name)
		}
		if err := os.WriteFile(path, []byte("mine"), 0644); err != nil {
			t.Fatal(err)
		}
		if _, err := syncSkill(true); err == nil {
			t.Fatalf("accepted local edit to %s", name)
		}
		if kept, err := os.ReadFile(path); err != nil || string(kept) != "mine" {
			t.Fatalf("overwrote local edit to %s", name)
		}
		if err := os.WriteFile(path, want, 0644); err != nil {
			t.Fatal(err)
		}
	}
}
func TestSummary(t *testing.T) {
	raw := M{"projects": []any{M{"project_id": "p", "draft_name": "a", "kind": "editor", "extra": "x"}}, "hasMore": true, "nextCursor": "b", "hostCapabilities": M{"long": "stuff"}}
	r := summary(raw)
	b, _ := json.Marshal(r)
	if strings.Contains(string(b), "extra") || r["nextCursor"] != "b" {
		t.Fatal(r)
	}
}
func TestVersion(t *testing.T) {
	if !newer("1.10.1", "1.9.8") || newer("1.0.0", "2.0.0") || newer("1.2.1", "1.2.1") {
		t.Fatal("version")
	}
}
func TestCancellation(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), time.Millisecond)
	defer cancel()
	o, c := execute(ctx, must(t, "task wait A"), func(context.Context, string, M) (M, error) { <-ctx.Done(); return nil, ctx.Err() })
	if c != 4 || o["taskId"] != "A" {
		t.Fatal(o)
	}
}
func TestQueryFields(t *testing.T) {
	p := must(t, "list --fields hostCapabilities.mcpAppsSupported")
	o, c := execute(t.Context(), p, func(context.Context, string, M) (M, error) {
		return M{"projects": []any{}, "hostCapabilities": M{"mcpAppsSupported": false, "big": "skip"}}, nil
	})
	if c != 0 || len(obj(o["fields"])) != 1 || obj(o["fields"])["hostCapabilities.mcpAppsSupported"] != false {
		t.Fatal(o)
	}
}
func TestUnknownThenComplete(t *testing.T) {
	p := must(t, "ai edit P --text hello --submit")
	calls := 0
	out, c := execute(t.Context(), p, func(_ context.Context, tool string, a M) (M, error) {
		calls++
		if calls == 1 {
			return M{"taskId": "A", "status": "unknown", "error": "timeout", "heartbeat": M{"tool": "get_task", "arguments": M{"kind": "editor", "taskId": "A"}, "pollAfterMs": 1}}, nil
		}
		if tool != "get_task" || a["taskId"] != "A" || calls > 2 {
			t.Fatalf("%s %v", tool, a)
		}
		return M{"status": "completed"}, nil
	})
	if c != 0 || calls != 2 {
		t.Fatal(out)
	}
}
func TestCatalog(t *testing.T) {
	d := t.TempDir()
	t.Setenv("VCUT_CONNECTOR_DIR", d)
	os.Mkdir(filepath.Join(d, "runtime"), 0700)
	os.WriteFile(filepath.Join(d, "runtime", "mcp-catalog.json"), []byte(`{"tools":[{"name":"mutate","inputSchema":{"required":["id"]}},{"name":"card","_meta":{"ui":{"visibility":["app"]}}}]}`), 0600)
	if !must(t, `mcp call mutate --args {"id":1}`).dry {
		t.Fatal("expected dry run")
	}
	if must(t, `mcp call mutate --args {"id":1} --execute`).dry {
		t.Fatal("expected execute")
	}
	for _, s := range []string{"mcp call card --execute", "mcp call unknown", "mcp call mutate --execute"} {
		if _, e := parse(strings.Fields(s)); e == nil {
			t.Error(s)
		}
	}
}

func TestConnectorOverride(t *testing.T) {
	t.Setenv("VCUT_CONNECTOR_DIR", "")
	t.Setenv("JY_CONNECTOR_DIR", "previous")
	if connector() != "previous" {
		t.Fatal("legacy override")
	}
	t.Setenv("VCUT_CONNECTOR_DIR", "new")
	if connector() != "new" {
		t.Fatal("new override")
	}
}
