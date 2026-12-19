package main

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type caller func(context.Context, string, M) (M, error)

func clipped(s string) string {
	r := []rune(s)
	if len(r) > 600 {
		return string(r[:600]) + "…"
	}
	return s
}
func asList(v any) []any  { a, _ := v.([]any); return a }
func hasItems(v any) bool { a, _ := v.([]any); return len(a) > 0 }
func blocked(r M) bool {
	g := obj(r["userGuidance"])
	return obj(r["pageContext"])["status"] == "verification_required" || obj(g["interaction"])["mode"] == "host_question" ||
		r["cardPresentation"] != nil || hasItems(r["cardPresentations"]) || hasItems(r["interactions"]) ||
		r["interactionCard"] != nil && obj(r["interactionCard"])["readOnly"] != true || r["resumeAction"] != nil ||
		obj(r["browserAction"])["state"] == "awaiting_client_open" || obj(r["heartbeat"])["state"] == "needs_input" ||
		r["requiresConfirmation"] == true || r["confirmationRequired"] == true || contains("waiting_user waiting_for_user requires_confirmation needs_input blocked not_submitted", str(r["status"]))
}
func summary(r M) M {
	o := pick(r, "status", "phase", "accepted", "opened", "openStatus", "projectId", "draftId", "workspaceId", "taskId", "kind", "installationStatus", "totalMatched", "hasMore", "nextCursor", "videoPath", "fileName", "ready", "agentReady", "agentSessionReady", "agentSessionId", "activeAgentSessionId", "exportJobId", "cursor", "terminal", "submissionState")
	if projects, ok := r["projects"].([]any); ok {
		rows := []M{}
		for _, v := range projects {
			x := obj(v)
			rows = append(rows, M{"id": x["project_id"], "name": x["draft_name"], "kind": x["kind"]})
		}
		o["projects"] = rows
	}
	g, f := obj(r["userGuidance"]), obj(r["failure"])
	if s := first(f["code"], r["code"], g["code"]); s != "" {
		o["nativeCode"] = s
	}
	if s := first(f["message"], obj(r["error"])["message"], r["message"], g["message"], r["error"]); s != "" {
		o["message"] = clipped(s)
	}
	last := obj(r["lastMessage"])
	if s := first(r["answer"], last["text"], last["content"], r["lastMessage"]); s != "" {
		o["answer"] = clipped(s)
	}
	if blocked(r) || r["isError"] == true {
		if s := first(g["action"], r["next"], obj(r["browserAction"])["instruction"]); s != "" {
			o["action"] = clipped(s)
		}
		if x := obj(g["interaction"])["question"]; x != nil {
			o["question"] = x
		}
		cards, _ := r["cardPresentations"].([]any)
		items, _ := r["interactions"].([]any)
		var pending []M
		for _, v := range append(append(items, cards...), r["interactionCard"], r["cardPresentation"]) {
			if x := obj(v); x != nil {
				pending = append(pending, pick(x, "cardId", "interactionId", "kind", "type", "title", "question", "message", "cost", "credits"))
			}
		}
		if len(pending) > 0 {
			o["pending"] = pending
		}
		if u := obj(r["browserEntry"])["url"]; u != nil {
			o["browserEntry"] = u
		}
		if a := obj(r["resumeAction"]); a != nil {
			o["resumeTool"] = a["tool"]
			if a["tool"] == "resume_open_and_submit_task" {
				o["resumeToken"] = obj(a["arguments"])["resumeToken"]
			}
		}
	}
	return o
}

// Recovery instructions never recommend a second write after dispatch.
func fallback(p plan, ids M, sent bool) M {
	m := M{"server": "jianying"}
	if p.tool == "preview_video" {
		m["tool"] = p.tool
		m["arguments"] = p.args
	} else if ids["taskId"] != nil && ids["kind"] != nil {
		m["tool"] = "get_task"
		m["arguments"] = pick(ids, "kind", "taskId")
	} else if p.read {
		m["tool"] = p.tool
		m["arguments"] = p.args
	} else if !sent {
		m["tool"] = p.tool
		m["action"] = "未发送，可在授权范围内用原参数直接调用官方 MCP"
	} else {
		m["tool"] = "get_jianying_state"
		m["arguments"] = M{"kind": first(ids["kind"], p.args["kind"], "editor")}
		m["action"] = "只核对原工程或导出文件，不重提。"
	}
	return m
}

// Accept only the two documented poll formats, bound to the original operation.
func poll(p plan, ids, r M) (string, M, time.Duration) {
	h := obj(r["heartbeat"])
	n := obj(r["nextAction"])
	if n == nil {
		n = h
	}
	tool := first(n["tool"], n["nextTool"])
	a := obj(n["arguments"])
	if a == nil {
		a = obj(n["nextArguments"])
	}
	ms, e := strconv.Atoi(fmt.Sprint(h["pollAfterMs"]))
	if e != nil || ms <= 0 || ms > 86400000 {
		return "", nil, 0
	}
	d := time.Duration(ms) * time.Millisecond
	if tool == "get_task" && p.flow == "task" && str(ids["taskId"]) != "" && str(a["taskId"]) == str(ids["taskId"]) && str(a["kind"]) == str(ids["kind"]) {
		return tool, pick(a, "kind", "taskId", "cursor", "waitSeconds", "syncToken"), d
	}
	if tool == "export_video" && p.flow == "export" {
		if p.args["projectId"] != nil {
			if a["projectId"] == p.args["projectId"] && a["requestId"] == p.args["requestId"] {
				return tool, p.args, d
			}
		} else if str(a["exportJobId"]) != "" && a["workspaceId"] == p.args["workspaceId"] && (p.args["videoId"] == nil || p.args["videoId"] == a["videoId"]) && (ids["exportJobId"] == nil || ids["exportJobId"] == a["exportJobId"]) {
			ids["exportJobId"] = a["exportJobId"]
			return tool, pick(a, "workspaceId", "videoId", "exportJobId"), d
		}
	}
	return "", nil, 0
}
func execute(ctx context.Context, p plan, call caller) (M, int) {
	if p.timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, p.timeout)
		defer cancel()
	}
	ids := pick(p.args, "kind", "requestId", "taskId", "projectId", "workspaceId", "exportJobId")
	if p.flow == "export" {
		ids["kind"] = "editor"
		if ids["workspaceId"] != nil {
			ids["kind"] = "hub"
		}
	}
	tool, args := p.tool, p.args
	var r M
	calls := 0
	finish := func(exit int, key, msg string) (M, int) {
		o := summary(r)
		for k, v := range ids {
			o[k] = v
		}
		if calls > 1 {
			o["calls"] = calls
		}
		if key != "" {
			o["code"] = key
			o["mcp"] = fallback(p, ids, calls > 0)
		}
		if msg != "" {
			o["message"] = clipped(msg)
		}
		if p.fields != "" {
			fields := M{}
			for _, path := range strings.Split(p.fields, ",") {
				var val any = r
				for _, part := range strings.Split(path, ".") {
					val = obj(val)[part]
				}
				fields[path] = val
			}
			o["fields"] = fields
		}
		if p.raw {
			o["receipt"] = r
		}
		if len(o) == 0 {
			o["status"] = "ok"
		}
		return o, exit
	}
	for {
		calls++
		var e error
		r, e = call(ctx, tool, args)
		if str(r["taskId"]) != "" && ids["taskId"] == nil {
			ids["taskId"] = r["taskId"]
		}
		if ctx.Err() != nil {
			return finish(4, "E_WAIT", "已停止本地等待，原操作可能仍在执行")
		}
		if e != nil {
			return finish(5, "E_RPC", e.Error())
		}
		if r == nil {
			return finish(5, "E_RPC", "空回执")
		}
		if ids["taskId"] != nil && r["taskId"] != nil && str(ids["taskId"]) != str(r["taskId"]) {
			return finish(6, "E_ID", "任务 ID 不一致")
		}
		for _, k := range []string{"taskId", "projectId", "workspaceId"} {
			if ids[k] == nil && str(r[k]) != "" {
				ids[k] = r[k]
			}
		}
		status := str(r["status"])
		if blocked(r) {
			return finish(3, "E_INPUT", "")
		}
		cancelled := p.tool == "cancel_task" && contains("cancelled canceled", status)
		failure := contains("failed error cancelled canceled partial rejected", status) && !cancelled
		if r["isError"] == true || r["failure"] != nil || r["error"] != nil && status != "unknown" || failure || r["ok"] == false {
			return finish(1, "E_NATIVE", "")
		}
		if cancelled && r["terminal"] == true {
			return finish(0, "", "")
		}
		if p.tool == "preview_video" && obj(r["hostCapabilities"])["mcpAppsSupported"] != true {
			return finish(3, "E_CARD", "终端无法播放预览卡片，请在剪映查看。未导出。")
		}
		if p.tool == "list_projects" && r["projects"] == nil {
			return finish(6, "E_REPLY", "未收到工程列表")
		}
		if p.flow == "" {
			return finish(0, "", "")
		}
		if contains("completed success succeeded finished", status) && r["terminal"] != false {
			if p.flow == "export" {
				info, err := os.Stat(str(r["videoPath"]))
				if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
					return finish(6, "E_FILE", "未找到有效导出文件，请核对原导出")
				}
			}
			return finish(0, "", "")
		}
		if r["terminal"] == true || r["retryable"] == false || obj(r["userGuidance"])["retryable"] == false {
			return finish(1, "E_STOP", "")
		}
		next, data, delay := poll(p, ids, r)
		if p.once {
			return finish(0, "", "")
		}
		if next == "" {
			return finish(6, "E_POLL", "缺少与原任务匹配的安全轮询参数")
		}
		select {
		case <-ctx.Done():
			return finish(4, "E_WAIT", "仅停止本地等待，未取消原任务")
		case <-time.After(delay):
		}
		tool, args = next, data
	}
}
