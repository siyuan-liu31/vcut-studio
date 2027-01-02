package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const capcutURL = "https://www.capcut.com/api/external_mcp"
const capcutHelp = `vcut capcut doctor | tools | schema 工具名      查询官方云端接口，无需登录
vcut capcut login | profile | logout          浏览器授权、检查账号、清除本机授权
vcut capcut upload-setup [--execute]           获取并校验官方上传脚本，需 Node.js 18+
vcut capcut upload 文件... [--execute]
vcut capcut edit --args @edit.json [--execute] | edit status 会话ID [事件ID]
vcut capcut draft start [--execute] | draft get 会话ID | draft check 会话ID 版本ID
vcut capcut draft push 草稿.json (--new | --session ID --base 版本ID) [--execute]
vcut capcut render 草稿.json [--fps N] [--request-id ID] [--execute] | render status 任务ID
vcut capcut call 工具名 [--args JSON|@文件|-] [--execute]
编辑、草稿、渲染可选 --project ID。文件内容须为完整 STDraft。云端写入和通用 call 默认离线预检。
预检仅显示草稿大小与摘要，--raw 展开正文。更新前核对版本，状态不明时查原任务。
--execute 可能传送素材、修改云工程或消耗额度。仅提交已授权操作。无自动重发，不控制本机剪映或 CapCut 窗口。`

func ccConnect(ctx context.Context, endpoint string, h *http.Client) (*mcp.ClientSession, error) {
	client := mcp.NewClient(&mcp.Implementation{Name: "vcut", Version: version}, nil)
	return client.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: endpoint, HTTPClient: h, DisableStandaloneSSE: true, MaxRetries: -1}, nil)
}

func ccDiscover(ctx context.Context, c *mcp.ClientSession, op, name string) (M, error) {
	names := []string{}
	for tool, err := range c.Tools(ctx, nil) {
		if err != nil {
			return nil, err
		}
		if op == "schema" && tool.Name == name {
			return M{"tool": tool}, nil
		}
		names = append(names, tool.Name)
	}
	if op == "schema" {
		return nil, fmt.Errorf("CapCut 无此工具 %q", name)
	}
	sort.Strings(names)
	if op == "tools" {
		return M{"tools": names}, nil
	}
	if len(names) == 0 {
		return nil, errors.New("CapCut 工具目录为空")
	}
	info := c.InitializeResult()
	return M{"vcut": version, "server": info.ServerInfo, "protocol": info.ProtocolVersion, "tools": len(names), "credentialsPresent": ccHasCredentials(), "uploaderReady": ccUploaderReady()}, nil
}

func capcut(a []string) int {
	if len(a) == 0 || contains("help -h --help", a[0]) || contains(strings.Join(a, " "), "--help") {
		return help([]string{"capcut"})
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	op := a[0]
	timeout := 2 * time.Minute
	if op == "login" {
		timeout = 5 * time.Minute
	}
	if op == "upload" {
		timeout = 30 * time.Minute
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	if len(a) == 1 && (op == "login" || op == "logout") {
		if err := ccAuth(ctx, op); err != nil {
			return problem(5, "E_CAPCUT_AUTH", err)
		}
		return emit(M{"operation": op, "ok": true}, 0)
	}
	if (len(a) == 1 && (op == "doctor" || op == "tools")) || (len(a) == 2 && op == "schema") {
		c, e := ccConnect(ctx, capcutURL, ccHTTP())
		if e != nil {
			return problem(5, "E_CONNECT", e)
		}
		defer c.Close()
		out, e := ccDiscover(ctx, c, op, a[len(a)-1])
		if e != nil {
			return problem(5, "E_DISCOVERY", e)
		}
		return emit(out, 0)
	}
	if op == "upload-setup" || op == "upload" {
		return ccUpload(ctx, a)
	}
	p, e := ccParse(a)
	if e != nil {
		return problem(2, "E_USAGE", e)
	}
	if p.dry {
		return emit(ccPreview(p), 0)
	}
	c, e := ccAuthorized(ctx)
	if e != nil {
		return problem(5, "E_CAPCUT_CONNECT", e)
	}
	defer c.Close()
	out, code := ccInvoke(ctx, c, p)
	return emit(out, code)
}

func ccInvoke(ctx context.Context, c *mcp.ClientSession, p plan) (M, int) {
	result, err := c.CallTool(ctx, &mcp.CallToolParams{Name: p.tool, Arguments: p.args})
	if err != nil {
		return M{"code": "E_CAPCUT_CALL", "tool": p.tool, "message": "调用未获得有效回执，请检查授权和原任务状态，勿重复提交", "request_id": p.args["request_id"]}, 5
	}
	out := M{"tool": p.tool, "result": result.StructuredContent}
	if result.StructuredContent == nil {
		out["result"] = result.Content
	}
	if result.IsError || len(result.InputRequests) > 0 {
		out["code"] = "E_CAPCUT_TOOL"
		if len(result.InputRequests) > 0 {
			out["code"] = "E_INPUT"
			out["inputRequests"] = result.InputRequests
		}
		return out, 6
	}
	return out, 0
}

func ccArgs(tool string, args M) M {
	if _, ok := args["OSName"]; !ok {
		osName := map[string]string{"darwin": "mac", "windows": "windows", "linux": "linux"}[runtime.GOOS]
		args["OSName"] = first(osName, "unknown")
	}
	if tool != "capcut_get_profile" {
		args["platform"] = "desktop"
	}
	return args
}
