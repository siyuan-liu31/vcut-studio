package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type plan struct {
	tool, flow, fields   string
	args                 M
	dry, once, raw, read bool
	timeout              time.Duration
}

func uid() string { b := make([]byte, 16); rand.Read(b); return hex.EncodeToString(b) }
func payload(s string) (M, error) {
	var b []byte
	var e error
	switch {
	case s == "":
		return M{}, nil
	case s == "-":
		b, e = io.ReadAll(os.Stdin)
	case strings.HasPrefix(s, "@"):
		b, e = os.ReadFile(s[1:])
	default:
		b = []byte(s)
	}
	if e != nil {
		return nil, e
	}
	var args M
	d := json.NewDecoder(strings.NewReader(string(b)))
	d.UseNumber()
	if d.Decode(&args) != nil || args == nil || d.Decode(new(any)) != io.EOF {
		return nil, fmt.Errorf("参数应为一个 JSON 对象")
	}
	return args, nil
}
func parse(a []string) (p plan, err error) {
	p.args = M{}
	opt := map[string]string{}
	var files, pos []string
	for i := 0; i < len(a); i++ {
		k, val, has := strings.Cut(a[i], "=")
		if !strings.HasPrefix(k, "--") {
			pos = append(pos, a[i])
			continue
		}
		k = k[2:]
		if contains("raw once submit confirm execute", k) {
			if has {
				return p, fmt.Errorf("--%s 不接受参数", k)
			}
			val = "1"
		} else if !has {
			i++
			if i == len(a) || strings.HasPrefix(a[i], "--") {
				return p, fmt.Errorf("--%s 缺少值", k)
			}
			val = a[i]
		}
		if strings.TrimSpace(val) == "" {
			return p, fmt.Errorf("--%s 不能为空", k)
		}
		if k == "file" {
			files = append(files, val)
			continue
		}
		if opt[k] != "" {
			return p, fmt.Errorf("重复参数 --%s", k)
		}
		opt[k] = val
	}
	if len(pos) == 0 {
		return p, fmt.Errorf("缺少命令")
	}
	get := func(k string) string { v := opt[k]; delete(opt, k); return v }
	if v := opt["kind"]; v != "" && !contains("editor hub", v) {
		return p, fmt.Errorf("kind 应为 editor 或 hub")
	}
	p.raw = get("raw") != ""
	p.fields = get("fields")
	kind := func() string { return first(get("kind"), "editor") }
	rid := func() string { return first(get("request-id"), uid()) }
	session := func() string { return first(get("session"), os.Getenv("CODEX_THREAD_ID"), uid()) }
	put := func(flag, key string) {
		if v := get(flag); v != "" {
			p.args[key] = v
		}
	}
	cmd := pos[0]
	pos = pos[1:]
	if contains("project ai hub task mcp", cmd) && len(pos) > 0 {
		cmd += " " + pos[0]
		pos = pos[1:]
	}
	target := func() string {
		if len(pos) == 0 {
			return ""
		}
		id := pos[0]
		pos = pos[1:]
		return id
	}
	switch cmd {
	case "doctor":
		p.tool = "get_jianying_installation"
		p.read = true
	case "project list", "list":
		p.tool = "list_projects"
		p.read = true
		put("query", "query")
		put("kind", "kind")
		put("cursor", "cursor")
		n, e := strconv.Atoi(first(get("limit"), "5"))
		if e != nil || n < 1 || n > 50 {
			return p, fmt.Errorf("limit 取值 1–50")
		}
		p.args["pageSize"] = n
	case "project state", "state":
		p.tool = "get_jianying_state"
		p.read = true
		p.args["kind"] = kind()
	case "project open", "open", "project create":
		p.args["kind"] = kind()
		p.args["hostConversationId"] = session()
		if cmd == "project create" {
			p.tool = "create_project"
			p.args["requestId"] = rid()
			put("name", "name")
			p.dry = get("confirm") == ""
		} else {
			p.tool = "open_project"
			p.args["projectId"] = target()
		}
	case "ai edit", "ai create", "hub create", "hub edit":
		p.flow = "task"
		p.args["kind"] = "editor"
		if strings.HasPrefix(cmd, "hub") {
			p.args["kind"] = "hub"
		}
		if strings.HasSuffix(cmd, "edit") {
			p.tool = "open_and_submit_task"
			p.args["projectId"] = target()
		} else {
			p.tool = "create_and_submit_task"
			put("name", "name")
		}
		p.args["requestId"] = rid()
		p.args["hostConversationId"] = session()
		prompt := get("text")
		if prompt == "-" {
			b, e := io.ReadAll(os.Stdin)
			if e != nil {
				return p, e
			}
			prompt = string(b)
		}
		if strings.TrimSpace(prompt) == "" || len([]rune(prompt)) >= 3000 {
			return p, fmt.Errorf("--text 需要 1–2999 字符")
		}
		p.args["user_request"] = prompt
		if len(files) > 10 {
			return p, fmt.Errorf("单次最多 10 个文件")
		}
		var attachments []M
		for _, path := range files {
			abs, e := filepath.Abs(path)
			if e != nil {
				return p, e
			}
			info, e := os.Stat(abs)
			if e != nil || !info.Mode().IsRegular() {
				return p, fmt.Errorf("素材不可用 %q", path)
			}
			attachments = append(attachments, M{"path": abs})
		}
		if len(files) > 0 {
			p.args["attachments"] = attachments
			files = nil
		}
		p.dry = get("submit") == ""
	case "task wait", "task status", "task cancel":
		p.args["kind"] = kind()
		p.args["taskId"] = target()
		p.flow = "task"
		if cmd == "task cancel" {
			p.tool = "cancel_task"
			p.dry = get("confirm") == ""
			p.args["confirmed"] = true
		} else {
			p.tool = "get_task"
			p.read = true
			p.once = cmd == "task status"
		}
	case "preview", "export":
		id := target()
		if kind() == "hub" {
			p.args["workspaceId"] = id
			put("video", "videoId")
		} else {
			p.args["projectId"] = id
		}
		if cmd == "preview" {
			p.tool = "preview_video"
			break
		}
		p.tool = "export_video"
		p.flow = "export"
		p.dry = get("confirm") == ""
		if p.args["projectId"] != nil {
			p.args["requestId"] = rid()
			p.args["confirmed"] = true
		} else {
			put("job", "exportJobId")
		}
		put("title", "title")
		put("dir", "directory")
		put("resolution", "resolution")
		put("format", "format")
		if v := str(p.args["format"]); v != "" && !contains("MP4 MOV", v) {
			return p, fmt.Errorf("格式应为 MP4 或 MOV")
		}
		if v := str(p.args["resolution"]); v != "" && !contains("original 480P 720P 1080P 2K 4K 8K", v) {
			return p, fmt.Errorf("无效分辨率")
		}
		if v := get("fps"); v != "" {
			n, e := strconv.ParseFloat(v, 64)
			if e != nil || !contains("23.976 23.98 24 25 29.97 30 50 59.94 60 120", v) {
				return p, fmt.Errorf("无效帧率")
			}
			p.args["frameRate"] = n
		}
	case "mcp call":
		p.tool = target()
		t, e := lookup(p.tool)
		if e != nil {
			return p, e
		}
		p.args, err = payload(get("args"))
		if err != nil {
			return p, err
		}
		for _, required := range asList(t.InputSchema["required"]) {
			if p.args[str(required)] == nil {
				return p, fmt.Errorf("缺少 %s，见 vcut help %s", required, t.Name)
			}
		}
		p.read = t.Annotations.ReadOnlyHint
		p.dry = get("execute") == "" && !p.read
		if appOnly(t) {
			return p, fmt.Errorf("%s 仅由官方交互卡片调用，请使用 MCP Apps 宿主", p.tool)
		}
	default:
		return p, fmt.Errorf("未知命令 %q，参见 vcut help", cmd)
	}
	if p.flow != "" {
		if get("once") != "" {
			p.once = true
		}
		if v := get("timeout"); v != "" {
			p.timeout, err = time.ParseDuration(v)
			if err != nil || p.timeout <= 0 {
				return p, fmt.Errorf("超时需指定正时长，如 5m")
			}
		}
	}
	if len(pos) > 0 || len(files) > 0 {
		return p, fmt.Errorf("多余参数，参见 vcut help %s", a[0])
	}
	for k := range opt {
		return p, fmt.Errorf("不支持 --%s，参见 vcut help %s", k, a[0])
	}
	for _, k := range []string{"taskId", "projectId", "workspaceId"} {
		if p.args[k] == "" {
			return p, fmt.Errorf("缺少 %s", k)
		}
	}
	if v, ok := p.args["kind"]; ok && v != "editor" && v != "hub" {
		return p, fmt.Errorf("kind 应为 editor 或 hub")
	}
	if v, ok := p.args["requestId"]; ok && !regexp.MustCompile("^[a-zA-Z0-9_-]{1,128}$").MatchString(str(v)) {
		return p, fmt.Errorf("无效 requestId")
	}
	return p, nil
}
func appOnly(t Tool) bool {
	v, _ := obj(t.Meta["ui"])["visibility"].([]any)
	return len(v) == 1 && v[0] == "app"
}
