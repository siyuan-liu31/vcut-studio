package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

func clipHome() string { return first(os.Getenv("VCUT_MANJIAN_HOME"), root()) }
func assetVersion() string {
	b, _ := exec.Command(binary("assetctl"), "--version").Output()
	var r M
	json.Unmarshal(b, &r)
	return str(obj(r["data"])["version"])
}
func quarkScript() string {
	return filepath.Join(filepath.Dir(skillDir()), "quarkclouddrive", "scripts", "quark-drive.cjs")
}
func quarkCmd(a []string) *exec.Cmd {
	if regular(quarkScript()) {
		return exec.Command("node", append([]string{quarkScript()}, a...)...)
	}
	return exec.Command("quarkclouddrive", a...)
}
func findCmd(a []string) (*exec.Cmd, string, error) {
	opts := map[string]string{}
	keyword := ""
	for i := 0; i < len(a); i++ {
		if strings.HasPrefix(a[i], "--") {
			k := strings.TrimPrefix(a[i], "--")
			i++
			if i >= len(a) || opts[k] != "" || strings.TrimSpace(a[i]) == "" || strings.HasPrefix(a[i], "-") {
				return nil, "", fmt.Errorf("检查 --%s 参数", k)
			}
			opts[k] = a[i]
		} else {
			if keyword != "" || strings.HasPrefix(a[i], "-") {
				return nil, "", fmt.Errorf("关键词请放在同一对引号内")
			}
			keyword = strings.TrimSpace(a[i])
		}
	}
	take := func(k string) string { v := opts[k]; delete(opts, k); return v }
	source := first(take("source"), "clips")
	limit := first(take("limit"), "5")
	n, e := strconv.Atoi(limit)
	if e != nil || n < 1 || n > 50 {
		return nil, "", fmt.Errorf("--limit 取值 1–50")
	}
	var cmd *exec.Cmd
	var args []string
	add := func(k, flag string) {
		if v := take(k); v != "" {
			args = append(args, "--"+flag, v)
		}
	}
	switch source {
	case "clips":
		mod := "manjian.search"
		if id := take("similar"); id != "" {
			if keyword != "" {
				return nil, "", fmt.Errorf("相似查找不能同时指定关键词")
			}
			mod = "manjian.similar"
			args = []string{"--id", id}
			add("distance", "max-distance")
		} else {
			if keyword != "" {
				args = append(args, keyword)
			}
			for _, k := range strings.Fields("id person action label tags episode status group offset min-seconds max-seconds") {
				add(k, k)
			}
		}
		add("show", "show")
		if dir := take("root"); dir != "" {
			abs, err := filepath.Abs(dir)
			if err != nil {
				return nil, "", err
			}
			args = append(args, "--root", abs)
		}
		cmd = exec.Command("python3", append([]string{"-B", "-m", mod, "--limit", limit}, args...)...)
		cmd.Dir = clipHome()
	case "asset":
		if dir := first(take("library"), os.Getenv("ASSET_LIBRARY")); dir != "" {
			if !regular(filepath.Join(dir, ".assetlib", "catalog.sqlite")) {
				return nil, "", fmt.Errorf("找不到已有资产库，未创建目录")
			}
			args = append(args, "--library", dir)
		}
		if id := take("resolve"); id != "" {
			if keyword != "" {
				return nil, "", fmt.Errorf("解析 ID 时请勿同时传关键词")
			}
			args = append(args, "resolve", id)
			add("revision", "revision")
		} else {
			args = append(args, "search", "--limit", limit)
			if keyword != "" {
				args = append(args, "--query", keyword)
			}
			add("show", "work")
			add("person", "character")
			for _, k := range strings.Fields("action kind season episode cursor") {
				add(k, k)
			}
		}
		cmd = exec.Command(binary("assetctl"), append(args, "--json")...)
	case "quark":
		if keyword == "" || len([]rune(keyword)) > 50 {
			return nil, "", fmt.Errorf("夸克搜索关键词应为 1–50 字")
		}
		args = []string{"search", "--keyword", keyword, "--size", "100"}
		add("type", "search-type")
		add("parent", "parent-fid")
		if v := os.Getenv("VCUT_QUARK_SESSION_INPUT"); v != "" {
			args = append(args, "--session-input", v)
		}
		if v := os.Getenv("VCUT_QUARK_SESSION_ID"); v != "" {
			args = append(args, "--session-id", v)
		}
		if os.Getenv("VCUT_QUARK_UPDATED") == "1" {
			args = append(args, "--skill-updated")
		}
		cmd = quarkCmd(args)
	default:
		return nil, "", fmt.Errorf("来源仅支持 clips、asset、quark")
	}
	for k := range opts {
		return nil, "", fmt.Errorf("%s 不支持 --%s", source, k)
	}
	return cmd, source, nil
}
func quarkResults(b []byte, limit int) (M, error) {
	s := bufio.NewScanner(bytes.NewReader(b))
	s.Buffer(make([]byte, 4096), 16<<20)
	var result, artifact M
	for s.Scan() {
		var line M
		if json.Unmarshal(s.Bytes(), &line) != nil {
			continue
		}
		switch line["type"] {
		case "result":
			result = line
		case "artifact":
			artifact = obj(line["data"])
		}
	}
	if s.Err() != nil || result == nil {
		return nil, fmt.Errorf("缺少夸克最终回执")
	}
	out := M{"source": "quark", "nativeCode": result["code"]}
	if v := result["notice"]; v != nil {
		out["notice"] = v
	}
	if fmt.Sprint(result["code"]) != "0" {
		return out, fmt.Errorf("%s", first(result["msg"], "夸克查询失败"))
	}
	d := obj(result["data"])
	rows := asList(d["file_list"])
	items := []M{}
	for _, v := range rows {
		if len(items) >= limit {
			break
		}
		items = append(items, pick(obj(v), "fid", "filename", "file_name", "size", "includeItems", "obj_category", "category", "updated_at", "check_link", "big_thumbnail"))
	}
	out["items"] = items
	for k, v := range pick(d, "total", "check_all_link", "browse_hint") {
		out[k] = v
	}
	if artifact != nil {
		out["artifact"] = pick(artifact, "count", "file_path", "format")
	}
	return out, nil
}
func localResults(b []byte, source string) (M, error) {
	var r M
	if e := json.Unmarshal(b, &r); e != nil {
		return nil, e
	}
	var data M
	var rows []any
	if source == "asset" {
		if r["ok"] != true {
			return nil, fmt.Errorf("%s", first(obj(r["error"])["message"], "资产查询失败"))
		}
		data = obj(r["data"])
		rows = asList(data["items"])
	} else {
		data = r
		rows = asList(r["results"])
	}
	out := pick(data, "total", "next_cursor", "offset", "reference", "skipped", "asset_id", "revision", "files", "segment")
	out["source"] = source
	if data["asset_id"] != nil {
		return out, nil
	}
	if rows == nil && data["total"] == nil {
		return nil, fmt.Errorf("索引回执格式不匹配")
	}
	items := []M{}
	for _, v := range rows {
		x := obj(v)
		row := pick(x, "id", "revision", "path", "title", "kind", "work", "show", "episode", "seconds", "person", "action", "status", "distance")
		if seg := obj(x["segment"]); seg != nil {
			row["sourceRange"] = pick(seg, "source_id", "source_revision", "start_us", "end_us")
		}
		items = append(items, row)
	}
	out["items"] = items
	return out, nil
}
func find(a []string) int {
	if len(a) > 0 && a[0] == "--help" {
		return help([]string{"find"})
	}
	if useLocal(a) {
		return localFind(a)
	}
	cmd, source, e := findCmd(a)
	if e != nil {
		return problem(2, "E_USAGE", e)
	}
	if c := require(source); c != 0 {
		return c
	}
	b, runErr := cmd.Output()
	var out M
	if source == "quark" {
		limit := 5
		for i, arg := range a {
			if arg == "--limit" {
				limit, _ = strconv.Atoi(a[i+1])
			}
		}
		out, e = quarkResults(b, limit)
	} else {
		out, e = localResults(b, source)
	}
	if e != nil || runErr != nil {
		if out == nil {
			out = M{"source": source}
		}
		out["code"] = "E_SEARCH"
		if e == nil {
			e = runErr
		}
		out["message"] = clipped(e.Error())
		if x, ok := runErr.(*exec.ExitError); ok && source != "quark" && len(x.Stderr) > 0 {
			out["message"] = clipped(strings.TrimSpace(string(x.Stderr)))
		}
		return emit(out, 12)
	}
	return emit(out, 0)
}
