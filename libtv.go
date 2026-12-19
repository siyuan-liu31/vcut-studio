package main

import (
	"crypto/sha256"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math"
	"os/exec"
	"strconv"
	"strings"
)

type videoFlags struct {
	project, group, model, refs, signature string
	credits                                float64
	cost, hd, video, submit                bool
}

func (f videoFlags) check(n M) (M, []string) {
	p := obj(obj(n["data"])["params"])
	settings := obj(p["settings"])
	model := str(p["model"])
	resolution := strings.ToLower(first(settings["resolution"], p["resolution"]))
	seconds, _ := strconv.ParseFloat(fmt.Sprint(settings["duration"]), 64)
	if math.IsInf(seconds, 0) || math.IsNaN(seconds) {
		seconds = 0
	}
	count, _ := strconv.Atoi(fmt.Sprint(p["count"]))
	if p["count"] == nil {
		count = 1
	}
	refs, _ := p["videoList"].([]any)
	mode := strings.ToLower(str(p["modeType"]))
	hasVideo := len(refs) > 0 || strings.HasPrefix(mode, "video") || f.refs == "video"
	// Include the prompt and references in the fingerprint, not in the response.
	b, _ := json.Marshal([]any{f.project, f.group, n["nodeKey"], p, f.credits, f.refs})
	token := fmt.Sprintf("%x", sha256.Sum256(b))[:16]
	out := M{"node": n["nodeKey"], "model": model, "mode": mode, "resolution": resolution, "duration": seconds, "count": count, "videoInputs": len(refs), "check": token}
	var needs []string
	if n["nodeType"] != "video" || !validID(str(n["nodeKey"])) {
		needs = append(needs, "video_node")
	}
	if model == "" || model != f.model {
		needs = append(needs, "model")
	}
	if !contains("none video", f.refs) {
		needs = append(needs, "check_inputs")
	}
	if hasVideo && (f.refs != "video" || !f.video) {
		needs = append(needs, "approve_video")
	}
	if resolution == "" {
		needs = append(needs, "resolution")
	}
	key := strings.ToLower(strings.ReplaceAll(model, " ", ""))
	seed := strings.Contains(key, "seedance2.5") || strings.Contains(key, "star-video2.5") || strings.Contains(key, "即梦2.5")
	if seed && resolution != "480p" && !f.hd {
		needs = append(needs, "approve_resolution")
	}
	if seconds <= 0 || count < 1 || f.credits <= 0 || math.IsInf(f.credits*float64(count), 0) || math.IsInf(f.credits/seconds, 0) || math.IsNaN(f.credits) {
		needs = append(needs, "estimate")
	} else {
		rate := f.credits / seconds
		out["creditsPerSecond"] = rate
		out["totalCredits"] = f.credits * float64(count)
		if rate > 20 && !f.cost {
			needs = append(needs, "approve_cost")
		}
	}
	if f.submit && f.signature != token {
		needs = append(needs, "check_again")
	}
	return out, needs
}
func validID(s string) bool {
	return strings.TrimSpace(s) != "" && !strings.HasPrefix(s, "-") && !contains("delete create list help", s)
}
func libJSON(args ...string) (M, error) {
	// No inherited stdin: piped node IDs would silently add input edges.
	b, e := exec.Command(binary("libtv"), args...).Output()
	if e != nil {
		if x, ok := e.(*exec.ExitError); ok {
			return nil, fmt.Errorf("%w %s", e, clipped(strings.TrimSpace(string(x.Stderr))))
		}
		return nil, e
	}
	var n M
	if json.Unmarshal(b, &n) != nil || n == nil {
		return nil, fmt.Errorf("需要唯一节点和 JSON 回执")
	}
	return n, nil
}
func generate(a []string) int {
	if len(a) == 0 || !validID(a[0]) {
		return problem(2, "E_USAGE", fmt.Errorf("vcut libtv generate 节点 --project 画布ID，参见 vcut help libtv"))
	}
	var f videoFlags
	set := flag.NewFlagSet("generate", flag.ContinueOnError)
	set.SetOutput(io.Discard)
	set.StringVar(&f.project, "project", "", "")
	set.StringVar(&f.group, "group", "", "")
	set.StringVar(&f.model, "model", "", "")
	set.StringVar(&f.refs, "refs", "", "")
	set.Float64Var(&f.credits, "credits", 0, "")
	set.StringVar(&f.signature, "check", "", "")
	set.BoolVar(&f.submit, "submit", false, "")
	set.BoolVar(&f.cost, "approve-cost", false, "")
	set.BoolVar(&f.video, "approve-video", false, "")
	set.BoolVar(&f.hd, "approve-resolution", false, "")
	if e := set.Parse(a[1:]); e != nil || set.NArg() != 0 || !validID(f.project) || f.group != "" && !validID(f.group) || math.IsNaN(f.credits) || math.IsInf(f.credits, 0) {
		return problem(2, "E_USAGE", fmt.Errorf("请核对画布和参数，参见 vcut help libtv"))
	}
	args := []string{"node", a[0], "-p", f.project}
	if f.group != "" {
		args = append(args, "-g", f.group)
	}
	n, e := libJSON(args...)
	if e != nil {
		return problem(8, "E_LIBTV", e)
	}
	out, needs := f.check(n)
	out["sent"] = false
	if len(needs) > 0 {
		out["needs"] = needs
		out["code"] = "E_PREFLIGHT"
		return emit(out, 3)
	}
	if !f.submit {
		return emit(out, 0)
	}
	args[1] = str(n["nodeKey"])
	result, e := libJSON(append(args, "--run")...)
	if e != nil {
		return emit(M{"code": "E_LIBTV", "node": args[1], "message": e.Error(), "action": "先核对节点状态，不要重跑"}, 8)
	}
	info := pick(result, "nodeKey", "status", "taskId", "error", "message")
	info["sent"] = true
	if !(fmt.Sprint(result["status"]) == "2" && str(obj(result["data"])["url"]) != "") && !contains("success succeeded completed finished done", strings.ToLower(str(result["status"]))) {
		info["code"] = "E_LIBTV"
		return emit(info, 8)
	}
	return emit(info, 0)
}
func libtv(a []string) int {
	if len(a) == 0 {
		return help([]string{"libtv"})
	}
	if c := require("libtv"); c != 0 {
		return c
	}
	if a[0] == "generate" {
		if len(a) > 1 && a[1] == "--help" {
			return help([]string{"libtv"})
		}
		return generate(a[1:])
	}
	if a[0] == "models" {
		if len(a) > 1 && a[1] == "--help" {
			return help([]string{"libtv"})
		}
		v, e := libJSON(append([]string{"model", "search", "--type", "video"}, a[1:]...)...)
		if e != nil {
			return problem(8, "E_LIBTV", e)
		}
		rows, _ := v["matches"].([]any)
		names := []string{}
		for _, r := range rows {
			names = append(names, str(obj(r)["modelName"]))
		}
		return emit(M{"models": names}, 0)
	}
	for _, arg := range a {
		if strings.HasPrefix(arg, "--run") || strings.HasPrefix(arg, "-r") || strings.HasPrefix(arg, "-") && !strings.HasPrefix(arg, "--") && strings.Contains(arg, "r") {
			return problem(3, "E_PREFLIGHT", fmt.Errorf("请先按节点检查，视频用 vcut libtv generate，禁止混合提交或整组重跑"))
		}
	}
	if strings.HasPrefix(a[0], "-") && !contains("--help -h --version -V", a[0]) || a[0] == "help" && len(a) > 1 && strings.HasPrefix(a[1], "-") {
		return problem(2, "E_USAGE", fmt.Errorf("请从子命令开始"))
	}
	if a[0] == "video" && len(a) > 1 && !(len(a) == 2 && contains("--help -h", a[1])) && !(len(a) == 3 && contains("--help -h", a[2])) && !(len(a) == 3 && a[1] == "hd" && a[2] == "list") {
		return problem(3, "E_PREFLIGHT", fmt.Errorf("超分或转正片需逐项确认视频输入、费用和分辨率，未提交"))
	}
	return passthrough(exec.Command(binary("libtv"), a...))
}
