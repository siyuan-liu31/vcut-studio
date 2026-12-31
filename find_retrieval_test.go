package main

import (
	"strings"
	"testing"
)

func TestClipSearchOptions(t *testing.T) {
	c, src, err := findCmd([]string{"--label", "打斗", "--label", "闪避", "--timed", "--reviewed", "--diagnostics", "--order", "inventory"})
	if err != nil || src != "clips" {
		t.Fatal(src, err)
	}
	args := strings.Join(c.Args, "|")
	for _, w := range []string{"--label|打斗 闪避", "--timed", "--reviewed", "--diagnostics", "--order|inventory"} {
		if !strings.Contains(args, w) {
			t.Fatal(args)
		}
	}
	result, e := localResults([]byte(`{"diagnostics":{"cache":"hit"},"results":[{"matched_by":["回头"],"provenance":{"action":"视觉补标"},"supplement":["夜色"],"intervals":[{"start_ms":12,"end_ms":199}],"raw":"omit"}]}`), "clips")
	if e != nil || obj(result["diagnostics"])["cache"] != "hit" {
		t.Fatal(result, e)
	}
	hit := obj(result["items"].([]M)[0])
	if hit["intervals"] == nil || hit["matched_by"] == nil || hit["provenance"] == nil || hit["supplement"] == nil || hit["raw"] != nil {
		t.Fatal(hit)
	}
}

func TestAgentClipSearch(t *testing.T) {
	c, src, err := findCmd([]string{"--source", "clips", "--person", "某人", "--must", "笑", "--must", "闭眼", "--any", "窗边 室内", "--prefer", "近景", "--exclude", "哭泣", "--semantic", "auto"})
	if err != nil || src != "clips" {
		t.Fatal(src, err)
	}
	args := strings.Join(c.Args, "|")
	for _, part := range []string{"--person|某人", "--must|笑 闭眼", "--any|窗边 室内", "--prefer|近景", "--exclude|哭泣", "--semantic|auto"} {
		if !strings.Contains(args, part) {
			t.Fatal(args)
		}
	}
	result, err := localResults([]byte(`{"diagnostics":{"agent":{"status":"ok"}},"results":[{"evidence":{"route":"lexical"}}]}`), "clips")
	if err != nil || obj(result["diagnostics"])["agent"] == nil || obj(result["items"].([]M)[0])["evidence"] == nil {
		t.Fatal(result, err)
	}
	for _, src := range []string{"quark", "asset"} {
		if _, _, err := findCmd([]string{"--source", src, "--must", "挥手"}); err == nil {
			t.Fatal(src)
		}
	}
}
