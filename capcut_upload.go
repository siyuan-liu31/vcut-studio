package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const ccBundle = "https://sf16-sg.tiktokcdn.com/obj/eden-sg/962370eh7nupenuhbo/capcut_codex_plugin/plugins_v41.zip"
const ccDigest = "e17e0d2160516e26684a1f6d72a41825fa3f32aca71883b992ccddd8f5743d4b"

func ccScript() string         { return filepath.Join(root(), "capcut", "0.4.1", "capcut-upload.mjs") }
func ccScriptOK(b []byte) bool { return fmt.Sprintf("%x", sha256.Sum256(b)) == ccDigest }
func ccUploaderReady() bool {
	b, e := os.ReadFile(ccScript())
	v := strings.TrimPrefix(installed("node"), "v")
	return e == nil && ccScriptOK(b) && v != "" && !newer("18.0.0", v)
}

func ccSetup(ctx context.Context, path string) error {
	if b, e := os.ReadFile(path); e == nil {
		if ccScriptOK(b) {
			return nil
		}
		return errors.New("已有不同上传脚本，保留原文件")
	}
	req, e := http.NewRequestWithContext(ctx, "GET", ccBundle, nil)
	if e != nil {
		return e
	}
	resp, e := ccHTTP().Do(req)
	if e != nil {
		return e
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("下载官方插件失败 (HTTP %d)", resp.StatusCode)
	}
	data, e := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if e != nil {
		return e
	}
	z, e := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if e != nil {
		return e
	}
	f, e := z.Open("plugins/codex/skills/capcut-upload/scripts/capcut-upload.mjs")
	if e != nil {
		return e
	}
	defer f.Close()
	b, e := io.ReadAll(io.LimitReader(f, 1<<20))
	if e != nil || !ccScriptOK(b) {
		return errors.New("官方上传脚本校验失败")
	}
	if e = os.MkdirAll(filepath.Dir(path), 0700); e != nil {
		return e
	}
	out, e := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return e
	}
	_, e = out.Write(b)
	ce := out.Close()
	if e != nil || ce != nil {
		os.Remove(path)
		return errors.Join(e, ce)
	}
	return nil
}

func ccFiles(paths []string) ([]M, error) {
	files := []M{}
	seen := map[string]bool{}
	for _, path := range paths {
		abs, e := filepath.Abs(path)
		if e != nil {
			return nil, e
		}
		name := filepath.Base(abs)
		if !regular(abs) || seen[name] {
			return nil, fmt.Errorf("需要现有文件且文件名不能重复 %s", name)
		}
		seen[name] = true
		files = append(files, M{"file": abs, "client_id": fmt.Sprint(len(files) + 1)})
	}
	return files, nil
}

func ccUpload(ctx context.Context, a []string) int {
	run := a[len(a)-1] == "--execute"
	if run {
		a = a[:len(a)-1]
	}
	if a[0] == "upload-setup" && len(a) == 1 {
		if !run {
			return emit(M{"state": "dry_run", "url": ccBundle, "script": ccScript(), "sent": false}, 0)
		}
		if e := ccSetup(ctx, ccScript()); e != nil {
			return problem(7, "E_INSTALL", e)
		}
		return emit(M{"script": ccScript(), "ready": ccUploaderReady()}, 0)
	}
	if a[0] != "upload" || len(a) < 2 {
		return problem(2, "E_USAGE", errors.New("vcut capcut upload 文件... [--execute]"))
	}
	for _, v := range a[1:] {
		if strings.HasPrefix(v, "--") {
			return problem(2, "E_USAGE", errors.New("仅支持在末尾加 --execute"))
		}
	}
	files, e := ccFiles(a[1:])
	if e != nil {
		return problem(2, "E_USAGE", e)
	}
	if !ccUploaderReady() {
		return problem(9, "E_DEP", errors.New("需要 Node.js 18+ 和 vcut capcut upload-setup --execute"))
	}
	encoded, _ := json.Marshal(files)
	command := func(mode string) *exec.Cmd {
		cmd := exec.CommandContext(ctx, "node", ccScript(), mode, "--files", string(encoded), "--json")
		cmd.Env = append(os.Environ(), "NODE_OPTIONS=", "NODE_PATH=")
		return cmd
	}
	b, e := command("--inspect").Output()
	var inspect M
	if e != nil || json.Unmarshal(b, &inspect) != nil || inspect["success"] != true || inspect["files"] == nil {
		return problem(2, "E_USAGE", errors.New("官方上传脚本未通过文件预检，请检查格式和大小"))
	}
	if !run {
		return emit(M{"state": "dry_run", "sent": false, "files": inspect["files"]}, 0)
	}
	c, e := ccAuthorized(ctx)
	if e != nil {
		return problem(5, "E_CAPCUT_CONNECT", e)
	}
	defer c.Close()
	name := "capcut_asset_upload_credential"
	r, e := c.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: ccArgs(name, M{"files": inspect["files"], "version": 1})})
	if e != nil || r.IsError || r.StructuredContent == nil {
		return problem(5, "E_CAPCUT_AUTH", errors.New("CapCut 未返回上传授权，未发送文件内容"))
	}
	session, e := json.Marshal(r.StructuredContent)
	if e != nil {
		return problem(6, "E_REPLY", errors.New("无法交接上传授权"))
	}
	cmd := command("--upload-session-stdin")
	cmd.Stdin = bytes.NewReader(session)
	b, e = cmd.Output()
	var result M
	if json.Unmarshal(b, &result) != nil || result == nil {
		return problem(6, "E_REPLY", errors.New("上传回执缺失，请核对云端状态，勿重复提交"))
	}
	if e != nil || result["success"] != true {
		result["code"] = "E_CAPCUT_UPLOAD"
		return emit(result, 6)
	}
	return emit(result, 0)
}
