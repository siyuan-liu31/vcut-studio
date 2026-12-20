package main

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// Personal presets live outside projects. Never copy their sample text or cover.
type captionPreset struct {
	Name          string
	Style         M
	Type, Version int
	Resources     []struct {
		Panel string
		ID    string `json:"resource_id"`
		Path  string `json:"file_path"`
	}
}

func presetFile(base, name string) (captionPreset, error) {
	var p captionPreset
	if !filepath.IsLocal(name) || filepath.Base(name) != name || strings.ContainsAny(name, "/\\:") {
		return p, errors.New("需要本机个人预设名")
	}
	root, err := filepath.EvalSymlinks(base)
	if err != nil {
		return p, err
	}
	dir := filepath.Join(root, "Presets", "Text_V2")
	if actual, e := filepath.EvalSymlinks(dir); e != nil || actual != dir {
		return p, errors.New("个人预设目录异常")
	}
	file := filepath.Join(dir, name+".textpreset")
	info, err := os.Lstat(file)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 2<<20 {
		return p, errors.New("未找到可读的个人预设")
	}
	raw, err := os.ReadFile(file)
	if err != nil || json.Unmarshal(raw, &p) != nil || p.Name != name || p.Type != 1 || p.Version != 6 || p.Style == nil {
		return p, errors.New("预设名称或版本不匹配，需要 Text_V2 v6")
	}
	return p, nil
}

func (p captionPreset) resource(base, panel, id string, dir bool) (string, error) {
	if _, err := strconv.ParseUint(id, 10, 64); err != nil {
		return "", errors.New("资源编号无效")
	}
	for _, v := range p.Resources {
		if v.Panel != panel || v.ID != id {
			continue
		}
		path, e := filepath.EvalSymlinks(v.Path)
		userDir, err := filepath.EvalSymlinks(base)
		if e != nil || err != nil || !filepath.IsAbs(path) {
			break
		}
		// Compare the resolved resource with the expected ID under the trusted
		// user directory. Resolving both sides would also trust redirected IDs.
		root := filepath.Join(userDir, "Cache", "effect", id)
		rel, err := filepath.Rel(root, path)
		if err != nil || !filepath.IsLocal(rel) {
			break
		}
		if st, e := os.Stat(path); e == nil && ((dir && st.IsDir()) || (!dir && st.Mode().IsRegular())) {
			return path, nil
		}
	}
	return "", fmt.Errorf("请检查剪映本机资源 %s，缓存缺失或位置不匹配", panel)
}

type captionLook struct{ text, rich, font, glow, position, scale M }

func captionRGB(s string) ([]float64, error) {
	b, err := hex.DecodeString(strings.TrimPrefix(s, "#"))
	if err != nil || len(b) != 3 || !strings.HasPrefix(s, "#") {
		return nil, errors.New("仅支持纯色 RGB")
	}
	return []float64{float64(b[0]) / 255, float64(b[1]) / 255, float64(b[2]) / 255}, nil
}

func (p captionPreset) look(base string) (captionLook, error) {
	var l captionLook
	s := p.Style
	for _, k := range strings.Fields("frame_item_checked curve_enable curve_checked shadow_checked has_underline bubbleResId flowerResId italic_degree rotation type_setting use_effect_default_color") {
		switch s[k] {
		case nil, false, "", float64(0):
		default:
			return l, fmt.Errorf("该版不支持 %s", k)
		}
	}
	for _, k := range strings.Fields("font_size alignment text_alpha global_alpha line_spacing letter_spacing border_width scale_x scale_y transform_x transform_y") {
		if _, ok := s[k].(float64); !ok {
			return l, fmt.Errorf("缺少数值 %s", k)
		}
	}
	if s["position_size_checked"] != true || s["transform_x"] != float64(0) || s["transform_y"].(float64) >= 0 || s["transform_y"].(float64) <= -1 ||
		s["font_size"].(float64) <= 0 || s["scale_x"].(float64) <= 0 || s["scale_y"].(float64) <= 0 || s["alignment"] != float64(1) {
		return l, errors.New("需要底部居中字幕预设，包含位置和尺寸")
	}
	if _, e := captionRGB(str(s["color"])); e != nil {
		return l, e
	}
	if str(s["font_name"]) == "" || s["border_width"].(float64) < 0 {
		return l, errors.New("字体或描边参数异常")
	}
	for _, k := range []string{"text_alpha", "global_alpha"} {
		if n := s[k].(float64); n < 0 || n > 1 {
			return l, errors.New("透明度参数异常")
		}
	}
	id := str(s["font_resource_id"])
	path, err := p.resource(base, "fonts", id, false)
	if err != nil {
		return l, err
	}
	l.font = M{"source_platform": 1, "resource_id": id, "effect_id": id, "title": s["font_name"], "path": path}
	l.position = M{"x": s["transform_x"], "y": s["transform_y"]}
	l.scale = M{"x": s["scale_x"], "y": s["scale_y"]}
	l.text = pick(s, "font_size", "font_resource_id", "alignment", "letter_spacing", "line_spacing", "text_alpha", "global_alpha")
	l.text["text_color"] = s["color"]
	l.text["font_path"] = path
	l.text["font_source_platform"] = 1
	l.text["is_rich_text"] = true
	l.text["has_shadow"] = false
	l.text["background_style"] = 0
	l.text["check_flag"] = 15
	var fill M
	if json.Unmarshal([]byte(str(s["fill_color"])), &fill) != nil || fill["render_type"] != "solid" || len(asList(obj(fill["solid"])["color"])) != 3 {
		return l, errors.New("仅支持纯色字填充")
	}
	for _, ch := range asList(obj(fill["solid"])["color"]) {
		if n, ok := ch.(float64); !ok || n < 0 || n > 1 {
			return l, errors.New("文字颜色参数异常")
		}
	}
	l.rich = M{"bold": s["has_bold_width"] == true, "size": s["font_size"], "font": M{"id": id, "path": path}, "fill": M{"alpha": s["text_alpha"], "content": fill}, "useLetterColor": true}
	l.text["border_width"] = 0
	l.text["border_alpha"] = 0
	if s["border_item_checked"] == true {
		rgb, e := captionRGB(str(s["border_color"]))
		if e != nil {
			return l, e
		}
		l.text["border_color"] = s["border_color"]
		l.text["border_alpha"] = 1
		l.text["border_mode"] = 0
		l.text["border_width"] = s["border_width"]
		l.rich["strokes"] = []any{M{"mode": 0, "width": s["border_width"], "alpha": 1, "content": M{"render_type": "solid", "solid": M{"alpha": 1, "color": rgb}}}}
	}
	if s["light_checked"] == true {
		light := str(s["light_res_id"])
		glowPath, e := p.resource(base, "tool_text_glow", light, true)
		if e != nil {
			return l, e
		}
		if s["light_style"] != float64(1) {
			return l, errors.New("当前仅支持轮廓光")
		}
		for _, k := range strings.Fields("light_range light_strength light_hor_degree light_ver_degree") {
			if n, ok := s[k].(float64); !ok || n < 0 || n > 1 {
				return l, fmt.Errorf("发光参数异常 %s", k)
			}
		}
		if _, e := captionRGB(str(s["light_color"])); e != nil {
			return l, e
		}
		l.text["check_flag"] = 79
		l.glow = M{"type": "bloom", "sub_type": "none", "panel_id": "tool_text_glow", "name": "轮廓光", "visible": true, "source_platform": 1, "platform": "all", "resource_id": light, "effect_id": light, "path": glowPath,
			"bloom_params": M{"color": s["light_color"], "strength": s["light_strength"], "range": s["light_range"], "dir_x": s["light_hor_degree"], "dir_y": s["light_ver_degree"]}}
	}
	return l, nil
}

// Preserve unmodified numeric fields (including 64-bit timestamps) exactly.
func captionJSON(data []byte) (M, error) {
	var m M
	dec := json.NewDecoder(bytes.NewReader(bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})))
	dec.UseNumber()
	if !utf8.Valid(data) || dec.Decode(&m) != nil || m == nil || dec.Decode(new(any)) != io.EOF {
		return nil, errors.New("需要可读的离线 JSON 副本")
	}
	return m, nil
}
func captionID() string {
	v := strings.ToUpper(uid())
	return v[:8] + "-" + v[8:12] + "-" + v[12:16] + "-" + v[16:20] + "-" + v[20:]
}

// Jianying exports the end offset in UTF-16 units or Unicode code points.
// Only numeric integer offsets are valid in a decoded draft.
func coversCaption(span []any, text string) bool {
	if len(span) != 2 || span[0] != json.Number("0") {
		return false
	}
	end, ok := span[1].(json.Number)
	if !ok {
		return false
	}
	n, err := end.Int64()
	return err == nil && (n == int64(utf8.RuneCountInString(text)) || n == int64(len(utf16.Encode([]rune(text)))))
}

func (l captionLook) apply(doc M, selected map[int]bool) (int, error) {
	m := obj(doc["materials"])
	tracks := asList(doc["tracks"])
	texts := map[string]M{}
	used := map[string]int{}
	fx := map[string]M{}
	if m["effects"] != nil && asList(m["effects"]) == nil {
		return 0, errors.New("效果列表异常")
	}
	for _, v := range asList(m["texts"]) {
		t := obj(v)
		id := str(t["id"])
		if id == "" || texts[id] != nil {
			return 0, errors.New("字幕素材编号缺失或重复")
		}
		texts[id] = t
	}
	for _, v := range asList(m["effects"]) {
		e := obj(v)
		id := str(e["id"])
		if id == "" || fx[id] != nil {
			return 0, errors.New("效果编号缺失或重复")
		}
		fx[id] = e
	}
	for _, tr := range tracks {
		for _, v := range asList(obj(tr)["segments"]) {
			used[str(obj(v)["material_id"])]++
		}
	}
	count := 0
	for i := range selected {
		if i < 0 || i >= len(tracks) || obj(tracks[i])["type"] != "text" || !hasItems(obj(tracks[i])["segments"]) {
			return 0, fmt.Errorf("轨道 %d 不是有效文字轨", i)
		}
	}
	for i, tr := range tracks {
		if !selected[i] {
			continue
		}
		for _, v := range asList(obj(tr)["segments"]) {
			seg := obj(v)
			mid := str(seg["material_id"])
			t := texts[mid]
			clip := obj(seg["clip"])
			for _, key := range []string{"extra_material_refs", "common_keyframes", "keyframe_refs"} {
				if seg[key] != nil && asList(seg[key]) == nil {
					return 0, fmt.Errorf("字幕片段的 %s 异常", key)
				}
			}
			yValue, _ := obj(clip["transform"])["y"].(json.Number)
			y, yerr := yValue.Float64()
			rotation, _ := clip["rotation"].(json.Number)
			if rot, e := rotation.Float64(); clip["rotation"] != nil && (e != nil || rot != 0) {
				return 0, errors.New("不覆盖已有旋转")
			}
			if t["type"] != "subtitle" || used[mid] != 1 || yerr != nil || !(y < 0 && y > -1) || hasItems(seg["common_keyframes"]) || hasItems(seg["keyframe_refs"]) || (t["base_content"] != nil && t["base_content"] != "") {
				return 0, fmt.Errorf("轨道 %d 包含非底部字幕、共享素材或关键帧", i)
			}
			body, e := captionJSON([]byte(str(t["content"])))
			styles := asList(body["styles"])
			text := str(body["text"])
			if e != nil || len(styles) != 1 || strings.TrimSpace(text) == "" {
				return 0, errors.New("字幕为空或含混合样式")
			}
			span := asList(obj(styles[0])["range"])
			if !coversCaption(span, text) {
				return 0, errors.New("字幕样式没有覆盖整句")
			}
			rich := M{"range": span}
			maps.Copy(rich, l.rich)
			body["styles"] = []any{rich}
			raw, err := json.Marshal(body)
			if err != nil {
				return 0, err
			}
			t["content"] = string(raw)
			for k, val := range l.text {
				// Rich text uses the stroke width from the preset. The legacy field has separate units.
				if k == "border_width" && t[k] != nil && l.rich["strokes"] != nil {
					continue
				}
				t[k] = val
			}
			font := M{"id": captionID()}
			maps.Copy(font, l.font)
			for _, a := range asList(t["fonts"]) {
				if f := obj(a); f["resource_id"] == font["resource_id"] && str(f["id"]) != "" {
					font["id"] = f["id"]
				}
			}
			t["fonts"] = []any{font}
			clip["transform"] = l.position
			clip["scale"] = l.scale
			refs := asList(seg["extra_material_refs"])
			found := false
			for _, ref := range refs {
				if str(ref) == "" {
					return 0, errors.New("字幕引用异常")
				}
				g := fx[str(ref)]
				if g["type"] != "bloom" {
					continue
				}
				actual, _ := json.Marshal(g["bloom_params"])
				desired, _ := json.Marshal(l.glow["bloom_params"])
				if found || l.glow == nil || g["resource_id"] != l.glow["resource_id"] || !bytes.Equal(actual, desired) {
					return 0, errors.New("已有其他发光效果，未覆盖")
				}
				found = true
			}
			if l.glow != nil && !found {
				glow := M{"id": captionID()}
				maps.Copy(glow, l.glow)
				m["effects"] = append(asList(m["effects"]), glow)
				seg["extra_material_refs"] = append(refs, glow["id"])
			}
			count++
		}
	}
	if count == 0 {
		return 0, errors.New("未指定字幕轨")
	}
	return count, nil
}

func listCaptionPresets(base string) (M, error) {
	items := []M{}
	entries, err := os.ReadDir(filepath.Join(base, "Presets", "Text_V2"))
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	for _, e := range entries {
		name, ok := strings.CutSuffix(e.Name(), ".textpreset")
		if !ok || !e.Type().IsRegular() {
			continue
		}
		p, err := presetFile(base, name)
		if err == nil {
			_, err = p.look(base)
		}
		row := M{"name": name, "supported": err == nil}
		if err != nil {
			row["reason"] = err.Error()
		} else {
			row["font"] = str(p.Style["font_name"])
			row["size"] = p.Style["font_size"]
			row["glow"] = p.Style["light_checked"] == true
			row["y"] = p.Style["transform_y"]
		}
		items = append(items, row)
	}
	return M{"presets": items, "sent": false}, nil
}

// Resolve aliases before checking the offline-only boundary.
func captionPath(base, path string, output bool) (string, error) {
	if !strings.EqualFold(filepath.Ext(path), ".json") {
		return "", errors.New("请指定离线 .json 文件")
	}
	dir, err := filepath.Abs(filepath.Dir(path))
	if err != nil {
		return "", err
	}
	dir, err = filepath.EvalSymlinks(dir)
	if err != nil {
		return "", err
	}
	root, err := filepath.EvalSymlinks(base)
	if err != nil {
		return "", err
	}
	parent, err := os.Stat(root)
	if err != nil {
		return "", err
	}
	for d := dir; ; d = filepath.Dir(d) {
		st, e := os.Stat(d)
		if e != nil {
			return "", e
		}
		if os.SameFile(st, parent) {
			return "", errors.New("请在剪映用户目录外使用离线副本")
		}
		if filepath.Dir(d) == d {
			break
		}
	}
	abs := filepath.Join(dir, filepath.Base(path))
	info, e := os.Lstat(abs)
	if output {
		if !os.IsNotExist(e) {
			return "", errors.New("输出必须是尚不存在的新文件")
		}
	} else if e != nil || !info.Mode().IsRegular() || info.Size() > 128<<20 {
		return "", errors.New("输入必须是 128 MiB 内的普通 JSON 文件")
	}
	return abs, nil
}

func writeCaptionCopy(dest string, doc M) error {
	f, e := os.CreateTemp(filepath.Dir(dest), ".vcut-captions-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	e = json.NewEncoder(f).Encode(doc)
	if closeErr := f.Close(); e != nil {
		return e
	} else if closeErr != nil {
		return closeErr
	}
	return os.Link(f.Name(), dest)
}

func applyCaptionPreset(base string, args []string) (M, error) {
	fs := flag.NewFlagSet("captions apply", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	name := fs.String("preset", "", "")
	in := fs.String("input", "", "")
	out := fs.String("output", "", "")
	run := fs.Bool("run", false, "")
	tracks := map[int]bool{}
	ids := []int{}
	fs.Func("track", "", func(v string) error {
		n, e := strconv.Atoi(v)
		if e != nil || n < 0 || tracks[n] {
			return errors.New("请输入不重复的非负轨道编号")
		}
		tracks[n] = true
		ids = append(ids, n)
		return nil
	})
	if err := fs.Parse(args); err != nil {
		return nil, err
	}
	if fs.NArg() != 0 || len(ids) == 0 || *name == "" || *in == "" || *out == "" {
		return nil, errors.New("需要 --preset --track --input --output，详见 vcut help captions")
	}
	p, err := presetFile(base, *name)
	if err != nil {
		return nil, err
	}
	l, err := p.look(base)
	if err != nil {
		return nil, err
	}
	src, err := captionPath(base, *in, false)
	if err != nil {
		return nil, err
	}
	dest, err := captionPath(base, *out, true)
	if err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(src)
	if err != nil {
		return nil, err
	}
	d, err := captionJSON(raw)
	if err != nil {
		return nil, err
	}
	count, err := l.apply(d, tracks)
	if err != nil {
		return nil, err
	}
	res := M{"state": "dry_run", "sent": false, "preset": p.Name, "tracks": ids, "captions": count, "output": dest}
	if *run {
		if err := writeCaptionCopy(dest, d); err != nil {
			return nil, err
		}
		res["state"] = "saved"
	}
	return res, nil
}
func captionCommand(args []string) int {
	home, err := os.UserHomeDir()
	if err != nil {
		return problem(2, "E_CAPTIONS", err)
	}
	base := filepath.Join(home, "Movies", "JianyingPro", "User Data")
	var res M
	if args[0] == "presets" {
		if len(args) != 1 {
			return problem(2, "E_USAGE", errors.New("vcut captions presets 不接收参数"))
		}
		res, err = listCaptionPresets(base)
	} else {
		res, err = applyCaptionPreset(base, args[1:])
	}
	if err != nil {
		return problem(2, "E_CAPTIONS", err)
	}
	return emit(res, 0)
}
