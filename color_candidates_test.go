package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func testVisualFeature(dim int) visualFrame {
	a := visualFrame{Embedding: make([]byte, 512), Layout: bytes.Repeat([]byte{8}, 16)}
	a.Embedding[dim] = 127
	return a
}

func TestReferenceSelection(t *testing.T) {
	o := uniformColor(45, 73, 112)
	obs := slices.Repeat([]colorObservation{o}, 120)
	flash := make([]bool, 120)
	flash[30] = true
	obs[90] = uniformColor(0, 0, 0)
	cuts := []int{0, 60}
	ids := referenceProbes(obs, cuts, flash, 24)
	if slices.Contains(ids, 30) || slices.Contains(ids, 90) || !slices.IsSorted(ids) || len(ids) < 4 {
		t.Fatal(ids)
	}
	features := slices.Repeat([]visualFrame{testVisualFeature(0)}, len(ids))
	selected, _ := selectVisualReferences(obs, cuts, ids, features)
	if len(selected) != 2 || selected[0] >= 60 || selected[1] < 60 {
		t.Fatal(selected)
	}
	features[1] = testVisualFeature(1)
	selected, _ = selectVisualReferences(obs, cuts, ids, features)
	if len(selected) != 3 || !slices.Contains(selected, ids[1]) {
		t.Fatal("semantic change lost", selected)
	}
	features[1] = testVisualFeature(0)
	features[1].Layout = make([]byte, 16)
	features[1].Layout[5] = 127
	selected, _ = selectVisualReferences(obs, cuts, ids, features)
	if len(selected) != 3 {
		t.Fatal("layout change lost", selected)
	}
	features[1] = features[0]
	obs[ids[1]] = uniformColor(240, 202, 217)
	selected, _ = selectVisualReferences(obs, cuts, ids, features)
	if len(selected) != 3 {
		t.Fatal("colour change lost", selected)
	}
}

func TestReferenceBudgets(t *testing.T) {
	n := maxVisionProbes + 1
	obs := slices.Repeat([]colorObservation{uniformColor(45, 73, 112)}, n)
	cuts := make([]int, n)
	for j := range cuts {
		cuts[j] = j
	}
	ids := referenceProbes(obs, cuts, make([]bool, n), 24)
	if len(ids) != maxVisionProbes {
		t.Fatal(len(ids))
	}
	features := slices.Repeat([]visualFrame{testVisualFeature(0)}, len(ids))
	selected, frames := selectVisualReferences(obs, cuts, ids, features)
	if len(selected) != maxVisionReferences || selected[0] > 5 || selected[len(selected)-1] < n-5 {
		t.Fatal(len(selected))
	}
	profile := adaptiveRecipe{Version: 4, Strength: 100, Style: &referenceStyle{Stage: 1, Frames: selected, Light: make([]float64, len(selected))}, Reference: slices.Repeat([]colorStats{obs[0].stats}, len(selected)), Vision: &visionProfile{"full", "", frames}}
	// Some valid base64 embeddings contain the characters "null".
	copy(profile.Vision.Frames[0].Embedding, []byte{158, 233, 101})
	data, err := json.MarshalIndent(profile, "", "  ")
	if err != nil || !bytes.Contains(data, []byte("null")) {
		t.Fatal("base64 fixture", err)
	}
	path := filepath.Join(t.TempDir(), "large.json")
	if err = os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	if _, r, err := readRecipe(path); err != nil || len(r.Reference) != maxVisionReferences {
		t.Fatal(err)
	}
}

func TestVisionCacheIdentity(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("VCUT_VISION_HOME", dir)
	t.Setenv("VCUT_COLOR_CACHE", filepath.Join(dir, "cache"))
	put := func(file, contents string) string {
		name := filepath.Join(dir, file)
		if err := os.WriteFile(name, []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
		return name
	}
	put("clip.onnx", "clip")
	put("det.onnx", "det")
	s := colorSource{path: put("a", "video"), end: 2}
	key := s.referenceKey("full", "ccw")
	s.path = put("b", "video")
	if key == "" || s.referenceKey("full", "ccw") != key || s.referenceKey("semantic", "ccw") == key || s.referenceKey("full", "cw") == key {
		t.Fatal("cache identity")
	}
	s.start = 1
	if s.referenceKey("full", "ccw") == key {
		t.Fatal("range")
	}
	s.start = 0
	put("b", "other")
	if s.referenceKey("full", "ccw") == key {
		t.Fatal("content replaced")
	}
	put("b", "video")
	put("det.onnx", "changed")
	if s.referenceKey("full", "ccw") == key {
		t.Fatal("model changed")
	}
	entry := referenceEntry{Scan: referenceScan{Samples: 1}, Recipe: adaptiveRecipe{Version: 4, Strength: 100, Style: &referenceStyle{Stage: 2, Frames: []int{0}, Light: []float64{0}}, Reference: []colorStats{uniformColor(60, 80, 50).stats}, Vision: &visionProfile{"full", "ccw", []visualFrame{testVisualFeature(2)}}}}
	if !storeReference(key, entry) {
		t.Fatal("write")
	}
	if _, ok := loadReference(key); !ok {
		t.Fatal("read")
	}
	data, _ := os.ReadFile(key)
	if err := os.WriteFile(key, bytes.Replace(data, []byte("100"), []byte("101"), 1), 0600); err != nil {
		t.Fatal(err)
	}
	if _, ok := loadReference(key); ok {
		t.Fatal("corruption accepted")
	}
	if !storeReference(key, entry) {
		t.Fatal("replace")
	}
	t.Setenv("VCUT_COLOR_CACHE", "off")
	if s.referenceKey("full", "ccw") != "" {
		t.Fatal("off")
	}
}
