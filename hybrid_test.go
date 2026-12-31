package main

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestAgentBatch(t *testing.T) {
	c, _, e := findCmd([]string{"--batch", "shots.json", "--unique", "--compact", "--suggest"})
	p, _ := filepath.Abs("shots.json")
	if e != nil || !strings.Contains(strings.Join(c.Args, " "), p) {
		t.Fatal(c, e)
	}
	for _, flag := range []string{"--unique", "--compact", "--suggest"} {
		if !strings.Contains(strings.Join(c.Args, " "), flag) {
			t.Fatal(c.Args)
		}
	}
	for _, a := range [][]string{{"--source", "asset", "--hybrid"}, {"--source", "quark", "--batch", "a"}, {"--similar", "x", "--suggest"}} {
		if _, _, err := findCmd(a); err == nil {
			t.Fatal(a)
		}
	}
	for _, v := range []string{`{"source":"clips","hybrid":true,"batch":[{"key":"a","items":[]}]}`, `{"source":"clips","hybrid":true,"items":[],"suggestions":[]}`} {
		if m, e := localResults([]byte(v), "clips"); e != nil || m["hybrid"] != true {
			t.Fatal(m, e)
		}
	}
	if _, e := localResults([]byte(`{"hybrid":true}`), "clips"); e == nil {
		t.Fatal("invalid payload")
	}
}

func TestAgentHistory(t *testing.T) {
	c, _, e := findCmd([]string{"--must", "奔跑", "--used-ids", "used.json", "--diverse"})
	p, _ := filepath.Abs("used.json")
	if e != nil || !strings.Contains(strings.Join(c.Args, " "), p) || !strings.Contains(strings.Join(c.Args, " "), "--diverse") {
		t.Fatal(c, e)
	}
}

func TestRotation(t *testing.T) {
	c, _, e := findCmd([]string{"--batch", "query.json", "--rank-mode", "balanced", "--seed", "v3", "--no-history"})
	if e != nil {
		t.Fatal(e)
	}
	a := strings.Join(c.Args, " ")
	for _, s := range []string{"--rank-mode balanced", "--seed v3", "--no-history"} {
		if !strings.Contains(a, s) {
			t.Fatal(a)
		}
	}
	if _, _, e := findCmd([]string{"--source", "asset", "--rank-mode", "explore"}); e == nil {
		t.Fatal("asset")
	}
}

func TestVisualClips(t *testing.T) {
	cmd, _, err := findCmd([]string{"--source", "clips", "--vision", "both", "--visual-text", "手握长剑", "--visual-detail", "长剑", "--visual-detail", "手部特写"})
	if err != nil {
		t.Fatal(err)
	}
	args := strings.Join(cmd.Args, " ")
	for _, s := range []string{"--vision both", "--visual-text 手握长剑", "--visual-detail 长剑 --visual-detail 手部特写"} {
		if !strings.Contains(args, s) {
			t.Fatal(args)
		}
	}
	for _, s := range []string{"asset", "quark"} {
		if _, _, err := findCmd([]string{"--source", s, "--vision", "both"}); err == nil {
			t.Fatal(s)
		}
	}
}

func TestHybridResponseContract(t *testing.T) {
	for _, body := range []string{
		`"items":[],"batch":[]`, `"items":[null]`, `"items":[],"suggestions":true`,
		`"batch":[{"key":"x","items":null}]`, `"batch":[{"key":"x","items":[],"visual_queue":[1]}]`,
		`"batch":[{"key":"x","items":[]},{"key":"x","items":[]}]`,
	} {
		if _, err := localResults([]byte(`{"source":"clips","hybrid":true,`+body+`}`), "clips"); err == nil {
			t.Errorf("accepted invalid hybrid result: %s", body)
		}
	}
	payload := []byte(`{"source":"clips","hybrid":true,"ranking":{"seed":"demo"},"batch":[{"key":"a","items":[],"suggestions":[{"id":"s"}],"visual_queue":[{"id":"v"}],"visual_status":{"state":"ready"}}]}`)
	result, err := localResults(payload, "clips")
	if err != nil || obj(result["ranking"])["seed"] != "demo" {
		t.Fatal(result, err)
	}
	page := obj(asList(result["batch"])[0])
	if len(asList(page["items"])) != 0 || len(asList(page["suggestions"])) != 1 || len(asList(page["visual_queue"])) != 1 || obj(page["visual_status"])["state"] != "ready" {
		t.Fatal(page)
	}
}

func TestClipOptionErrors(t *testing.T) {
	for _, args := range [][]string{
		{"--visual-detail", "eye"}, {"--visual-text", "face"},
		{"--vision", "both", "--visual-detail", "a", "--visual-detail", "b", "--visual-detail", "c", "--visual-detail", "d"},
		{"--unique"}, {"--rank-mode", "precise", "--seed", "x"}, {"--timed", "--must", "a"},
		{"--batch", "shots.json", "--reviewed"}, {"--hybrid", "--timed"},
	} {
		if _, _, err := findCmd(args); err == nil {
			t.Errorf("accepted %q", args)
		}
	}
}
