package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/oauth2"
)

func TestCapcutPlans(t *testing.T) {
	doc := filepath.Join(t.TempDir(), "test.json")
	content := `{"tracks":[],"id":9223372036854775807}`
	if e := os.WriteFile(doc, []byte(content), 0600); e != nil {
		t.Fatal(e)
	}
	for _, test := range []struct {
		args, tool string
		dry        bool
	}{
		{"draft start", "start_stdraft_session", true},
		{"draft get abc", "get_stdraft_snapshot", false},
		{"draft check abc def", "check_stdraft_state", false},
		{"draft push DOC --new", "push_stdraft_snapshot", true},
		{"draft push DOC --session abc --base def --execute", "push_stdraft_snapshot", false},
		{"render DOC --fps 30 --request-id stable", "codeact_render_submit", true},
		{"render status result", "codeact_render_query", false},
		{"edit status abc 42", "capcut_ailab_poll_edit_progress", false},
		{`edit --args {"assets":[{"file_name":"a.mp4","resource_id":"1"}],"query":"edit"}`, "capcut_ailab_start_edit", true},
		{"call custom", "custom", true},
		{"call custom --execute", "custom", false},
		{"profile", "capcut_get_profile", false},
	} {
		a := strings.Fields(test.args)
		for i, v := range a {
			if v == "DOC" {
				a[i] = doc
			}
		}
		p, e := ccParse(a)
		if e != nil || p.tool != test.tool || p.dry != test.dry {
			t.Fatalf("%s: %#v %v", test.args, p, e)
		}
		if strings.Contains(test.args, "DOC") && p.args["stdraft_json"] != content {
			t.Fatal("draft changed")
		}
		if strings.Contains(test.args, "--base") && (p.args["base_package_id"] != "def" || p.args["session_id"] != "abc") {
			t.Fatal("revision lost")
		}
		if p.tool == "custom" && len(p.args) != 0 {
			t.Fatal("raw arguments changed")
		}
	}
	for _, a := range [][]string{
		{"edit"}, {"edit", "--args", "null"}, {"profile", "--args", "{}"}, {"call", "capcut_asset_upload_credential", "--execute"},
		{"draft", "push", doc}, {"draft", "push", doc, "--base", "123"}, {"draft", "push", doc, "--new", "--base", "123"},
		{"render", doc, "--fps", "0"}, {"render", doc, "--execute", "--execute"}, {"render", doc, "--run"},
		{"draft", "get", " "}, {"call", " capcut_asset_upload_credential "}, {"render", doc, "--request-id", strings.Repeat("x", 129)},
	} {
		if _, e := ccParse(a); e == nil {
			t.Error("accepted", a)
		}
	}
}

func TestCapcutOAuth(t *testing.T) {
	var challenge, redirect atomic.Value
	var refresh atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/oauth/register":
			var data struct {
				URIs []string `json:"redirect_uris"`
			}
			if json.NewDecoder(r.Body).Decode(&data) != nil || len(data.URIs) != 1 || !strings.HasPrefix(data.URIs[0], "http://127.0.0.1:") {
				t.Error("redirect")
				w.WriteHeader(400)
				return
			}
			redirect.Store(data.URIs[0])
			fmt.Fprint(w, `{"client_id":"public-test"}`)
		case "/oauth/token":
			if r.FormValue("client_id") != "public-test" {
				t.Error("client id")
			}
			if r.FormValue("grant_type") == "refresh_token" {
				refresh.Add(1)
				if r.FormValue("refresh_token") != "refresh-test" {
					t.Error("refresh")
				}
				fmt.Fprint(w, `{"access_token":"new-test","expires_in":3600}`)
				return
			}
			if r.FormValue("code") != "expected" || oauth2.S256ChallengeFromVerifier(r.FormValue("code_verifier")) != challenge.Load() {
				t.Error("PKCE")
			}
			fmt.Fprint(w, `{"access_token":"access-test","refresh_token":"refresh-test","expires_in":3600}`)
		default:
			w.WriteHeader(404)
		}
	}))
	defer server.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	cred, e := ccLogin(ctx, server.URL, func(raw string) error {
		u, err := url.Parse(raw)
		if err != nil {
			return err
		}
		q := u.Query()
		if q.Get("redirect_uri") != redirect.Load() || q.Get("scope") != "capcut:mcp" || q.Get("code_challenge_method") != "S256" || q.Get("resource") != server.URL {
			t.Fatal("oauth parameters")
		}
		challenge.Store(q.Get("code_challenge"))
		for _, state := range []string{"wrong", q.Get("state")} {
			r, err := http.Get(q.Get("redirect_uri") + "?code=expected&state=" + state)
			if err != nil {
				return err
			}
			r.Body.Close()
			if (r.StatusCode == 200) != (state != "wrong") {
				t.Fatal("state not enforced")
			}
		}
		return nil
	})
	if e != nil || cred.Token.AccessToken != "access-test" {
		t.Fatal(e)
	}
	path := filepath.Join(t.TempDir(), "credentials", "test.json")
	if e = ccSave(path, cred); e != nil {
		t.Fatal(e)
	}
	st, e := os.Stat(path)
	if e != nil || runtime.GOOS != "windows" && st.Mode().Perm() != 0600 {
		t.Fatal("permissions", e)
	}
	if _, e = ccToken(ctx, path, server.URL); e != nil || refresh.Load() != 0 {
		t.Fatal("unnecessary refresh", e)
	}
	cred.Token.Expiry = time.Now().Add(-time.Minute)
	if e = ccSave(path, cred); e != nil {
		t.Fatal(e)
	}
	for range 2 {
		tok, e := ccToken(ctx, path, server.URL)
		if e != nil || tok.AccessToken != "new-test" || tok.RefreshToken != "refresh-test" {
			t.Fatal("token", e)
		}
	}
	if refresh.Load() != 1 {
		t.Fatal("repeated refresh")
	}
}

func TestCapcutTransport(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.Header.Get("Authorization") != "" {
			t.Error("unexpected request")
		}
		var rpc M
		if json.NewDecoder(r.Body).Decode(&rpc) != nil {
			t.Error("request")
			return
		}
		var result M
		switch rpc["method"] {
		case "server/discover":
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(M{"jsonrpc": "2.0", "id": rpc["id"], "error": M{"code": -32601, "message": "Method not found"}})
			return
		case "initialize":
			result = M{"protocolVersion": obj(rpc["params"])["protocolVersion"], "capabilities": M{"tools": M{}}, "serverInfo": M{"name": "fake", "version": "1"}}
		case "notifications/initialized":
			w.WriteHeader(202)
			return
		case "tools/list":
			result = M{"tools": []M{{"name": "example", "inputSchema": M{"type": "object"}}}}
		case "tools/call":
			calls.Add(1)
			if obj(rpc["params"])["name"] == "fail" {
				w.WriteHeader(502)
				return
			}
			result = M{"content": []M{}, "structuredContent": M{"id": "123"}}
		default:
			t.Errorf("unexpected method %v", rpc["method"])
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(M{"jsonrpc": "2.0", "id": rpc["id"], "result": result})
	}))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	c, e := ccConnect(ctx, srv.URL, ccHTTP())
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	if _, e = ccDiscover(ctx, c, "schema", "example"); e != nil {
		t.Fatal(e)
	}
	out, code := ccInvoke(ctx, c, plan{tool: "example", args: M{}})
	if code != 0 || obj(out["result"])["id"] != "123" {
		t.Fatal(out)
	}
	if _, code = ccInvoke(ctx, c, plan{tool: "fail", args: M{}}); code == 0 || calls.Load() != 2 {
		t.Fatal("unexpected retry or missing failure")
	}
}

func TestCapcutUploadGuard(t *testing.T) {
	path := filepath.Join(t.TempDir(), "input.mp4")
	if e := os.WriteFile(path, []byte("fixture"), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e := ccFiles([]string{path, path}); e == nil {
		t.Fatal("duplicate")
	}
	if _, e := ccFiles([]string{path}); e != nil {
		t.Fatal(e)
	}
	if e := ccSetup(t.Context(), path); e == nil {
		t.Fatal("accepted a modified script")
	}
}

func TestCapcutPreview(t *testing.T) {
	doc := `{"tracks":["private media path"]}`
	p := plan{tool: "push_stdraft_snapshot", args: M{"stdraft_json": doc, "base_package_id": "v1"}}
	view := ccPreview(p)
	b, _ := json.Marshal(view)
	if strings.Contains(string(b), "private") || view["sent"] != false || obj(view["arguments"])["base_package_id"] != "v1" || p.args["stdraft_json"] != doc {
		t.Fatal("preview or mutation", view)
	}
	p.raw = true
	if obj(ccPreview(p)["arguments"])["stdraft_json"] != doc {
		t.Fatal("cannot inspect full draft")
	}
}
