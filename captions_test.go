package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func captionFixture(t *testing.T) (string, string, string) {
	t.Helper()
	dir := t.TempDir()
	base := filepath.Join(dir, "User Data")
	write := func(name, body string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(name), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	font := filepath.Join(base, "Cache", "effect", "101", "demo.ttf")
	glow := filepath.Join(base, "Cache", "effect", "202")
	write(font, "fixture")
	write(filepath.Join(glow, "config"), "fixture")
	p := M{"name": "demo", "content": "NEVER_COPY", "type": 1, "version": 6,
		"resources": []M{{"panel": "fonts", "resource_id": "101", "file_path": font}, {"panel": "tool_text_glow", "resource_id": "202", "file_path": glow}},
		"style": M{"font_name": "fixture", "font_resource_id": "101", "font_size": 7, "color": "#ffffff",
			"has_bold_width": true, "text_alpha": 1, "global_alpha": 1, "line_spacing": 0.02, "letter_spacing": 0, "alignment": 1,
			"fill_color":          `{"render_type":"solid","solid":{"alpha":1,"color":[1,1,1]}}`,
			"border_item_checked": true, "border_color": "#000000", "border_width": 0.08,
			"position_size_checked": true, "scale_x": 1, "scale_y": 1, "transform_x": 0, "transform_y": -0.7,
			"light_checked": true, "light_style": 1, "light_color": "#ffffff", "light_res_id": "202",
			"light_range": 0.4, "light_strength": 0.5, "light_hor_degree": 0.5, "light_ver_degree": 0.5}}
	b, _ := json.Marshal(p)
	write(filepath.Join(base, "Presets", "Text_V2", "demo.textpreset"), string(b))
	in := filepath.Join(dir, "input.json")
	write(in, `{"timestamp":9007199254740993,"materials":{"texts":[
 {"id":"a","type":"subtitle","border_width":0.06,"content":"{\"text\":\"测🎬\",\"styles\":[{\"range\":[0,3]}]}"},
 {"id":"b","type":"subtitle","content":"Title"}]},
 "tracks":[{"type":"video"},{"type":"text","segments":[{"material_id":"a","clip":{"transform":{"y":-0.6}},"target_timerange":{"start":9007199254740993}}]},
 {"type":"text","segments":[{"material_id":"b","clip":{"transform":{"y":0.6}}}]}]}`)
	return base, in, filepath.Join(dir, "out.json")
}

func captionRead(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
func TestCaptionRoundTrip(t *testing.T) {
	base, in, out := captionFixture(t)
	rows, e := listCaptionPresets(base)
	b, _ := json.Marshal(rows)
	if e != nil || bytes.Contains(b, []byte("NEVER_COPY")) || bytes.Contains(b, []byte("demo.ttf")) || !bytes.Contains(b, []byte(`"supported":true`)) {
		t.Fatal(string(b), e)
	}
	args := []string{"--preset", "demo", "--input", in, "--output", out, "--track", "1"}
	src := captionRead(t, in)
	r, e := applyCaptionPreset(base, args)
	if e != nil || r["state"] != "dry_run" || r["captions"] != 1 {
		t.Fatal(r, e)
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatal("dry run wrote output")
	}
	args = append(args, "--run")
	if _, e = applyCaptionPreset(base, args); e != nil {
		t.Fatal(e)
	}
	raw := captionRead(t, out)
	if _, e = applyCaptionPreset(base, args); e == nil {
		t.Fatal("destination already exists")
	}
	if !bytes.Equal(src, captionRead(t, in)) || !bytes.Equal(raw, captionRead(t, out)) || bytes.Contains(raw, []byte("NEVER_COPY")) || bytes.Count(raw, []byte("9007199254740993")) != 2 {
		t.Fatal("input, timestamp, or sample text")
	}
	d, e := captionJSON(raw)
	if e != nil {
		t.Fatal(e)
	}
	orig, _ := captionJSON(src)
	for _, i := range []int{0, 2} {
		if !reflect.DeepEqual(asList(d["tracks"])[i], asList(orig["tracks"])[i]) {
			t.Fatal("other track changed")
		}
	}
	m := obj(d["materials"])
	c := obj(asList(m["texts"])[0])
	body, e := captionJSON([]byte(str(c["content"])))
	if e != nil || body["text"] != "测🎬" || c["border_width"] != json.Number("0.06") || len(asList(m["effects"])) != 1 {
		t.Fatal("caption metadata")
	}
	style := obj(asList(body["styles"])[0])
	if style["size"] != json.Number("7") || style["bold"] != true || obj(asList(style["strokes"])[0])["width"] != json.Number("0.08") {
		t.Fatal(style)
	}
	args[3], args[5] = out, out+".json"
	if _, e = applyCaptionPreset(base, args); e != nil || !bytes.Equal(raw, captionRead(t, args[5])) {
		t.Fatal("repeat", e)
	}
}
func TestCaptionReject(t *testing.T) {
	base, in, out := captionFixture(t)
	args := []string{"--preset", "demo", "--input", in, "--output", out, "--run"}
	for _, v := range [][]string{nil, {"--track", "-1"}, {"--track", "1", "--track", "2"}, {"--track", "1", "--track", "1"}, {"--track", "0"}, {"--track", "99"}} {
		if _, e := applyCaptionPreset(base, append(args, v...)); e == nil {
			t.Fatal(v)
		}
	}
	if _, e := presetFile(base, "../demo"); e == nil {
		t.Fatal("escaped preset directory")
	}
	if _, e := captionPath(base, filepath.Join(base, "bad.json"), true); e == nil {
		t.Fatal("live path")
	}
	if e := os.Symlink(base, filepath.Join(filepath.Dir(in), "alias")); e == nil {
		if _, e := captionPath(base, filepath.Join(filepath.Dir(in), "alias", "bad.json"), true); e == nil {
			t.Fatal("symlink")
		}
	}
	p, e := presetFile(base, "demo")
	if e != nil {
		t.Fatal(e)
	}
	l, e := p.look(base)
	if e != nil {
		t.Fatal(e)
	}
	for _, change := range []func(M, M, M){
		func(d, s, c M) { s["common_keyframes"] = []any{"key"} },
		func(d, s, c M) { obj(s["clip"])["rotation"] = 45 },
		func(d, s, c M) { s["material_id"] = "b" },
		func(d, s, c M) { c["content"] = `{"text":"a","styles":[{},{}]}` },
		func(d, s, c M) { c["content"] = `{"text":"a","styles":[{"range":[0,5]}]}` },
		func(d, s, c M) { s["extra_material_refs"] = "broken" },
	} {
		d, _ := captionJSON(captionRead(t, in))
		seg := obj(asList(obj(asList(d["tracks"])[1])["segments"])[0])
		change(d, seg, obj(asList(obj(d["materials"])["texts"])[0]))
		if _, e := l.apply(d, map[int]bool{1: true}); e == nil {
			t.Fatal("unsafe caption accepted")
		}
	}
	p.Style["shadow_checked"] = true
	if _, e := p.look(base); e == nil {
		t.Fatal("shadow")
	}
	delete(p.Style, "shadow_checked")
	if err := os.Remove(p.Resources[0].Path); err != nil {
		t.Fatal(err)
	}
	if _, e := p.look(base); e == nil {
		t.Fatal("missing resource")
	}
	if _, e := os.Stat(out); !os.IsNotExist(e) {
		t.Fatal("unexpected output")
	}
}

func TestCaptionResourceBoundary(t *testing.T) {
	base, in, _ := captionFixture(t)
	p, err := presetFile(base, "demo")
	if err != nil {
		t.Fatal(err)
	}
	// A matching resource ID cannot make a path outside the cache valid.
	cache := filepath.Dir(p.Resources[0].Path)
	outside := filepath.Join(filepath.Dir(in), "elsewhere")
	if err = os.Rename(cache, outside); err != nil {
		t.Fatal(err)
	}
	if err = os.Symlink(outside, cache); err != nil {
		t.Skip(err)
	}
	if _, err = p.look(base); err == nil {
		t.Fatal("accepted resource outside cache")
	}
}

func TestCaptionRejectInvalidGeometry(t *testing.T) {
	base, in, _ := captionFixture(t)
	p, err := presetFile(base, "demo")
	if err != nil {
		t.Fatal(err)
	}
	l, err := p.look(base)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"y", "range", "base_content"} {
		doc, err := captionJSON(captionRead(t, in))
		if err != nil {
			t.Fatal(err)
		}
		seg := obj(asList(obj(asList(doc["tracks"])[1])["segments"])[0])
		text := obj(asList(obj(doc["materials"])["texts"])[0])
		switch key {
		case "y":
			obj(obj(seg["clip"])["transform"])["y"] = "-0.7"
		case "range":
			text["content"] = `{"text":"A","styles":[{"range":["0","1"]}]}`
		case "base_content":
			text["base_content"] = M{"text": "do not change"}
		}
		if _, err = l.apply(doc, map[int]bool{1: true}); err == nil {
			t.Errorf("accepted malformed %s", key)
		}
	}
}
