package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const version = "0.10.0"

type M = map[string]any

func obj(x any) M      { m, _ := x.(M); return m }
func str(x any) string { s, _ := x.(string); return s }
func first(xs ...any) string {
	for _, x := range xs {
		if s := str(x); s != "" {
			return s
		}
	}
	return ""
}
func pick(src M, keys ...string) M {
	out := M{}
	for _, k := range keys {
		if v := src[k]; v != nil {
			out[k] = v
		}
	}
	return out
}
func emit(v M, code int) int {
	if err := json.NewEncoder(os.Stdout).Encode(v); err != nil {
		fmt.Fprintln(os.Stderr, "E_REPLY", err)
		return 6
	}
	return code
}
func problem(code int, key string, err error) int {
	return emit(M{"code": key, "message": err.Error()}, code)
}

func connectorOverride() string {
	return first(os.Getenv("VCUT_CONNECTOR_DIR"), os.Getenv("JY_CONNECTOR_DIR"))
}
func connector() string {
	if d := connectorOverride(); d != "" {
		return d
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local", "share", "vcut", "connector", "node_modules", "@capcut", "jianying-mcp")
}
func command() *exec.Cmd {
	return exec.Command("node", filepath.Join(connector(), "bin", "jianying-mcp.cjs"))
}

type Tool struct {
	Name        string
	Description string
	InputSchema M
	Annotations struct{ ReadOnlyHint bool }
	Meta        M `json:"_meta"`
}
type Catalog struct {
	Version      string
	Tools        []Tool
	Instructions string
}

func catalog() (Catalog, error) {
	var c Catalog
	b, e := os.ReadFile(filepath.Join(connector(), "runtime", "mcp-catalog.json"))
	if e != nil {
		return c, e
	}
	e = json.Unmarshal(b, &c)
	return c, e
}
func lookup(name string) (Tool, error) {
	c, e := catalog()
	if e != nil {
		return Tool{}, e
	}
	for _, t := range c.Tools {
		if t.Name == name {
			return t, nil
		}
	}
	return Tool{}, fmt.Errorf("未知工具 %q，参见 vcut tools", name)
}

func passthrough(cmd *exec.Cmd) int {
	if cmd.Err != nil {
		for _, name := range []string{"cutcli", "libtv"} {
			if cmd.Path == binary(name) {
				if c := require(name); c != 0 {
					return c
				}
			}
		}
	}
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	err := cmd.Run()
	if err == nil {
		return 0
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return exit.ExitCode()
	}
	return problem(127, "E_EXEC", err)
}
func call(session *mcp.ClientSession) caller {
	return func(ctx context.Context, tool string, args M) (M, error) {
		ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
		defer cancel()
		result, e := session.CallTool(ctx, &mcp.CallToolParams{Name: tool, Arguments: args})
		if e != nil {
			return nil, e
		}
		r := obj(result.StructuredContent)
		if r == nil {
			for _, part := range result.Content {
				if t, ok := part.(*mcp.TextContent); ok {
					if json.Unmarshal([]byte(t.Text), &r) != nil {
						r = M{"message": t.Text}
					}
					break
				}
			}
		}
		if r == nil {
			return nil, errors.New("MCP 回执为空或无法解析")
		}
		if result.IsError {
			r["isError"] = true
		}
		return r, nil
	}
}
func connect(ctx context.Context) (*mcp.ClientSession, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	client := mcp.NewClient(&mcp.Implementation{Name: "vcut", Version: version}, nil)
	return client.Connect(ctx, &mcp.CommandTransport{Command: command(), TerminateDuration: 2 * time.Second}, nil)
}

const legacy = "auth draft cloud timer captions images videos audios effects filters sticker keyframes masks text-style query config setup docs"

func contains(list, s string) bool {
	for _, v := range strings.Fields(list) {
		if v == s {
			return true
		}
	}
	return false
}
func main() { os.Exit(cli(os.Args[1:])) }
func cli(a []string) int {
	if len(a) == 0 {
		return help(nil)
	}
	if len(a) > 1 && a[1] == "--help" && contains("plugins deps media repair color voice animate motion fx enhance upscale interpolate hf find quark index similar tag", a[0]) {
		return help(a[:1])
	}
	switch a[0] {
	case "editor":
		return editorCommand(a[1:])
	case "timeline":
		return timelineCommand(a[1:])
	case "otioz":
		return otiozCommand(a[1:])
	case "capcut":
		return capcut(a[1:])
	case "color":
		return colorCommand(a[1:])
	case "repair":
		return repair(a[1:])
	case "voice":
		return voice(a[1:])
	case "animate":
		return animate(a[1:])
	case "fx":
		return effects(a[1:])
	case "motion":
		return motionAnalyze(a[1:])
	case "enhance", "upscale", "interpolate":
		return enhance(a)
	case "index":
		return indexCommand(a[1:])
	case "similar":
		if len(a) < 2 {
			return help([]string{"similar"})
		}
		return localFind(append([]string{"--similar"}, a[1:]...))
	case "tag":
		return tagCommand(a[1:])
	case "find":
		return find(a[1:])
	case "quark":
		if len(a) < 2 {
			return help([]string{"quark"})
		}
		if a[1] != "search" {
			return problem(2, "E_USAGE", fmt.Errorf("仅支持 vcut quark search 关键词"))
		}
		if len(a) == 3 && a[2] == "--help" {
			return help([]string{"quark"})
		}
		return find(append([]string{"--source", "quark"}, a[2:]...))
	case "plugins":
		return plugins()
	case "deps":
		return deps(a[1:])
	case "hf":
		return hyperframes(a[1:])
	case "media":
		return media(a[1:])
	case "libtv":
		return libtv(a[1:])
	case "update":
		return update(a[1:])
	case "install":
		if len(a) > 1 && (a[1] == "--help" || a[1] == "-h") {
			return help(a[:1])
		}
		req := []string{"install"}
		if contains(strings.Join(a[1:], " "), "--codex") {
			req = append(req, "codex")
		}
		if c := require(req...); c != 0 {
			return c
		}
		out, e := install(a[1:])
		if e != nil {
			return problem(7, "E_INSTALL", e)
		}
		return emit(out, 0)
	case "captions":
		if len(a) == 1 || contains("-h --help", a[1]) {
			return help(a[:1])
		}
		if a[1] == "presets" || a[1] == "apply" {
			if len(a) == 3 && contains("-h --help", a[2]) {
				return help(a[:1])
			}
			return captionCommand(a[1:])
		}
	case "legacy", "cutcli":
		return passthrough(exec.Command(binary("cutcli"), a[1:]...))
	case "--version", "-V", "version":
		fmt.Println("vcut", version)
		return 0
	case "help", "--help", "-h":
		return help(a[1:])
	case "tools":
		return help([]string{"tools"})
	case "notice":
		return help([]string{"notice"})
	case "mcp":
		if len(a) == 1 || len(a) == 2 && a[1] == "serve" {
			if c := require("editor"); c != 0 {
				return c
			}
			return passthrough(command())
		}
	}
	if contains(legacy, a[0]) || a[0] == "--pretty" || a[0] == "--env-file" || strings.HasPrefix(a[0], "--env-file=") {
		return passthrough(exec.Command(binary("cutcli"), a...))
	}
	for _, s := range a[1:] {
		if s == "--help" || s == "-h" {
			return help(a[:1])
		}
	}
	if a[0] == "mcp" {
		if c := require("editor"); c != 0 {
			return c
		}
	}
	p, err := parse(a)
	if err != nil {
		return problem(2, "E_USAGE", err)
	}
	if p.dry {
		return emit(M{"state": "dry_run", "tool": p.tool, "arguments": p.args, "sent": false}, 0)
	}
	if c := require("editor"); c != 0 {
		return c
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	c, err := connect(ctx)
	if err != nil {
		return emit(M{"code": "E_CONNECT", "message": err.Error(), "sent": false, "mcp": fallback(p, nil, false)}, 5)
	}
	defer c.Close()
	if p.tool == "get_jianying_installation" && a[0] == "doctor" {
		tools, e := c.ListTools(ctx, nil)
		if e != nil {
			return problem(5, "E_DISCOVERY", e)
		}
		info := c.InitializeResult().ServerInfo
		r, code := execute(ctx, p, call(c))
		r["vcut"] = version
		r["connector"] = info.Version
		r["tools"] = len(tools.Tools)
		if b, e := exec.Command(binary("cutcli"), "--version").Output(); e == nil {
			r["cutcli"] = strings.TrimSpace(string(b))
		}
		if r["installationStatus"] != "ready" && code == 0 {
			r["code"] = "E_CLIENT"
			code = 3
		}
		if b, e := exec.Command(binary("libtv"), "--version").Output(); e == nil {
			r["libtv"] = strings.TrimSpace(string(b))
		}
		return emit(r, code)
	}
	out, code := execute(ctx, p, call(c))
	return emit(out, code)
}
