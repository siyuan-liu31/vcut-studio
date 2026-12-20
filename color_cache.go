package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
)

// Bump this namespace whenever decoding, selection or feature semantics change.
const referenceRevision = "shot-library-v1"

type referenceEntry struct {
	Scan   referenceScan  `json:"scan"`
	Recipe adaptiveRecipe `json:"recipe"`
}
type cacheEnvelope struct {
	Digest  string          `json:"digest"`
	Payload json.RawMessage `json:"payload"`
}

func referenceCacheDir() string {
	if dir := os.Getenv("VCUT_COLOR_CACHE"); dir != "" {
		if filepath.IsAbs(dir) {
			return dir
		}
		return ""
	}
	dir, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "vcut", "color")
}

// Deliberately omit target, reference path, output strength and finishing stage.
func (s colorSource) referenceKey(mode, rotate string) string {
	dir := referenceCacheDir()
	if dir == "" {
		return ""
	}
	h := sha256.New()
	fmt.Fprintf(h, "%s/%s/%s/%g/%g/%t/%s/%x", referenceRevision, mode, rotate, s.start, s.end, s.still, s.matrix, sha256.Sum256([]byte(visionWorker)))
	paths := []string{s.path, filepath.Join(visionHome(), "clip.onnx")}
	if mode == "full" {
		paths = append(paths, filepath.Join(visionHome(), "det.onnx"))
	}
	for _, path := range paths {
		f, err := os.Open(path)
		if err != nil {
			return ""
		}
		digest := sha256.New()
		_, err = io.Copy(digest, f)
		f.Close()
		if err != nil {
			return ""
		}
		h.Write(digest.Sum(nil))
	}
	return filepath.Join(dir, fmt.Sprintf("%x.json", h.Sum(nil)))
}

func cacheDigest(path string, raw []byte) string {
	h := sha256.New()
	io.WriteString(h, filepath.Base(path))
	h.Write(raw)
	return fmt.Sprintf("%x", h.Sum(nil))
}

func loadReference(path string) (*referenceEntry, bool) {
	st, err := os.Lstat(path)
	if err != nil || !st.Mode().IsRegular() || st.Size() > 4<<20 {
		return nil, false
	}
	raw, err := os.ReadFile(path)
	var env cacheEnvelope
	var entry referenceEntry
	if err != nil || json.Unmarshal(raw, &env) != nil || env.Digest != cacheDigest(path, env.Payload) || json.Unmarshal(env.Payload, &entry) != nil {
		return nil, false
	}
	a := entry.Recipe
	if a.Version != 4 || a.validate() != nil || entry.Scan.Samples <= a.Style.Frames[len(a.Reference)-1] {
		return nil, false
	}
	return &entry, true
}

func storeReference(path string, e referenceEntry) bool {
	if e.Recipe.validate() != nil {
		return false
	}
	payload, err := json.Marshal(e)
	if err != nil {
		return false
	}
	raw, err := json.Marshal(cacheEnvelope{cacheDigest(path, payload), payload})
	dir := filepath.Dir(path)
	if err != nil || len(raw) > 4<<20 || os.MkdirAll(dir, 0700) != nil {
		return false
	}
	f, err := os.CreateTemp(dir, ".ref-*")
	if err != nil {
		return false
	}
	defer os.Remove(f.Name())
	_, err = f.Write(raw)
	return f.Close() == nil && err == nil && os.Rename(f.Name(), path) == nil
}

func (s colorSource) buildReference(o colorOptions) (*adaptiveRecipe, M, error) {
	start := time.Now()
	stage := o.stage
	if stage == 0 {
		stage = 2
	}
	if o.vision == "" {
		a, scan, err := s.scanReference(stage, "", "")
		if err != nil {
			return nil, nil, err
		}
		return a, scan.summary(s, a), nil
	}
	path := s.referenceKey(o.vision, o.rotate)
	state := "disabled"
	var a *adaptiveRecipe
	var scan referenceScan
	if cached, ok := loadReference(path); ok {
		state = "hit"
		a, scan = &cached.Recipe, cached.Scan
		a.Style.Stage = stage
	} else {
		var err error
		a, scan, err = s.scanReference(stage, o.vision, o.rotate)
		if err != nil {
			return nil, nil, err
		}
		if path != "" {
			state = "miss"
			if o.run {
				if storeReference(path, referenceEntry{scan, *a}) {
					state = "created"
				} else {
					state = "write-failed"
				}
			}
		}
	}
	m := scan.summary(s, a)
	m["cache"], m["analysisSeconds"] = state, time.Since(start).Seconds()
	if path != "" {
		m["cacheFile"] = path
	}
	return a, m, nil
}
