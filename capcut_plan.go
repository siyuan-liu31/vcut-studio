package main

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
)

func ccParse(a []string) (plan, error) {
	p := plan{args: M{}, dry: true}
	var pos []string
	opts := map[string]string{}
	usage := errors.New("命令或参数不正确，请查看 vcut help capcut")
	for i := 0; i < len(a); i++ {
		k := a[i]
		if k == "" || strings.TrimSpace(k) != k {
			return p, usage
		}
		if !strings.HasPrefix(k, "--") {
			pos = append(pos, k)
			continue
		}
		if opts[k] != "" {
			return p, usage
		}
		if k == "--execute" || k == "--new" || k == "--raw" {
			opts[k] = "1"
			continue
		}
		i++
		if i >= len(a) || strings.HasPrefix(a[i], "--") || strings.TrimSpace(a[i]) == "" {
			return p, usage
		}
		opts[k] = a[i]
	}
	if len(pos) == 0 {
		return p, usage
	}
	take := func(k string) string { v := opts[k]; delete(opts, k); return v }
	run := take("--execute") != ""
	p.raw = take("--raw") != ""
	n := len(pos)
	switch pos[0] {
	case "call", "edit":
		if pos[0] == "edit" && (n == 3 || n == 4) && pos[1] == "status" {
			p.tool, p.dry = "capcut_ailab_poll_edit_progress", false
			p.args = M{"session_id": pos[2], "after_event_id": "0"}
			if n == 4 {
				p.args["after_event_id"] = pos[3]
			}
			break
		}
		args, e := payload(take("--args"))
		if e != nil {
			return p, e
		}
		p.args = args
		if pos[0] == "call" {
			if n != 2 {
				return p, usage
			}
			p.tool = pos[1]
			if strings.EqualFold(p.tool, "capcut_asset_upload_credential") {
				return p, errors.New("上传凭据仅经 vcut capcut upload 在内存中交接")
			}
		} else {
			if n != 1 {
				return p, usage
			}
			p.tool = "capcut_ailab_start_edit"
			files, _ := args["assets"].([]any)
			if len(files) == 0 || strings.TrimSpace(str(args["query"])) == "" {
				return p, errors.New("edit 需要 query 和已上传的 assets")
			}
			for _, item := range files {
				if str(obj(item)["resource_id"]) == "" || str(obj(item)["file_name"]) == "" {
					return p, errors.New("素材缺少 resource_id 或 file_name")
				}
			}
		}
	case "profile":
		if n != 1 {
			return p, usage
		}
		p.tool, p.dry = "capcut_get_profile", false
	case "draft", "render":
		switch {
		case pos[0] == "draft" && n == 2 && pos[1] == "start":
			p.tool = "start_stdraft_session"
		case pos[0] == "draft" && n == 3 && pos[1] == "get":
			p.tool, p.dry = "get_stdraft_snapshot", false
			p.args["session_id"] = pos[2]
		case pos[0] == "draft" && n == 4 && pos[1] == "check":
			p.tool, p.dry = "check_stdraft_state", false
			p.args = M{"session_id": pos[2], "local_package_id": pos[3]}
		case pos[0] == "render" && n == 3 && pos[1] == "status":
			p.tool, p.dry = "codeact_render_query", false
			p.args["task_id"] = pos[2]
		case (pos[0] == "draft" && n == 3 && pos[1] == "push") || (pos[0] == "render" && n == 2 && pos[1] != "status"):
			b, e := os.ReadFile(pos[n-1])
			if e != nil {
				return p, e
			}
			var doc map[string]json.RawMessage
			if json.Unmarshal(b, &doc) != nil || len(doc) == 0 {
				return p, errors.New("需要完整 STDraft JSON 对象")
			}
			p.args["stdraft_json"] = string(b)
			if pos[0] == "draft" {
				p.tool = "push_stdraft_snapshot"
				sid, base := take("--session"), take("--base")
				if take("--new") == "" {
					if sid == "" || base == "" {
						return p, errors.New("更新已有草稿须同时给出 --session 和 --base")
					}
				} else if base != "" {
					return p, usage
				}
				if sid != "" {
					p.args["session_id"] = sid
				}
				p.args["base_package_id"] = base
			} else {
				p.tool = "codeact_render_submit"
				if fps := take("--fps"); fps != "" {
					v, e := strconv.ParseInt(fps, 10, 32)
					if e != nil || v < 1 {
						return p, usage
					}
					p.args["fps"] = v
				}
				if id := take("--request-id"); id != "" {
					if len(id) > 128 {
						return p, usage
					}
					p.args["request_id"] = id
				}
			}
		default:
			return p, usage
		}
	default:
		return p, usage
	}
	if pos[0] != "call" {
		if pos[0] != "profile" {
			if id := take("--project"); id != "" {
				p.args["project_id"] = id
			}
		}
		ccArgs(p.tool, p.args)
	}
	if len(opts) > 0 {
		return p, errors.New("存在不适用的选项，请查看 vcut help capcut")
	}
	if run {
		p.dry = false
	}
	return p, nil
}

// Keep complete timelines out of the chat unless explicitly requested.
// The original JSON string in p.args remains unchanged for submission.
func ccPreview(p plan) M {
	args := M{}
	for key, value := range p.args {
		if !p.raw && key == "stdraft_json" {
			if doc, ok := value.(string); ok {
				args[key] = M{"bytes": len(doc), "sha256": fmt.Sprintf("%x", sha256.Sum256([]byte(doc)))}
				continue
			}
		}
		args[key] = value
	}
	return M{"state": "dry_run", "tool": p.tool, "sent": false, "arguments": args}
}
