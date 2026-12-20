package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestFXCatalog(t *testing.T) {
	var cards []struct {
		ID, Name, Mode, Cue, Method, Avoid, Check string
		Scenes                                    []string
	}
	if err := json.Unmarshal(effectsCatalog, &cards); err != nil {
		t.Fatal(err)
	}
	ids := map[string]bool{}
	for _, c := range cards {
		if c.ID == "" || ids[c.ID] || c.Name == "" || len(c.Scenes) == 0 || !contains("motion composite", c.Mode) || c.Method == "" || c.Check == "" || c.Avoid == "" || c.Cue == "" {
			t.Fatal(c)
		}
		ids[c.ID] = true
	}
	if !ids["mirror"] || !ids["hold"] || !ids["lift"] {
		t.Fatal(ids)
	}
}
func TestFXPreview(t *testing.T) {
	out := filepath.Join(t.TempDir(), "preview")
	a := []string{"fx", "plan", "effects.json", "--output", out}
	if cli(a) != 0 {
		t.Fatal("dry run failed")
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatal("preview wrote files")
	}
	if cli(append(a, "--fps", "0")) == 0 {
		t.Fatal("invalid rate accepted")
	}
	if err := os.Mkdir(out, 0700); err != nil {
		t.Fatal(err)
	}
	if cli(a) == 0 {
		t.Fatal("accepted existing directory")
	}
	if contains(legacy, "fx") || !contains(legacy, "effects") {
		t.Fatal("legacy routing")
	}
}
