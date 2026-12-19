package main

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

//go:embed package.json package-lock.json skills/vcut
var assets embed.FS

func ensureFiles(dir, prefix string, names ...string) error {
	for _, name := range names {
		path := filepath.Join(dir, name)
		data, e := assets.ReadFile(prefix + name)
		if e != nil {
			return e
		}
		if existing, err := os.ReadFile(path); err == nil {
			if !bytes.Equal(existing, data) {
				return fmt.Errorf("已有不同文件，保留原样 %s", path)
			}
			continue
		} else if !os.IsNotExist(err) {
			return err
		}
		if e = os.MkdirAll(filepath.Dir(path), 0755); e != nil {
			return e
		}
		f, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
		if e != nil {
			return e
		}
		_, e = f.Write(data)
		ce := f.Close()
		if e != nil {
			return e
		}
		if ce != nil {
			return ce
		}
	}
	return nil
}
func register() (string, error) {
	b, e := exec.Command("codex", "mcp", "list", "--json").Output()
	if e != nil {
		return "", fmt.Errorf("无法核对 Codex MCP 列表，未注册 %w", e)
	}
	var entries []struct {
		Name      string
		Transport struct {
			Command string
			Args    []string
		}
	}
	if e = json.Unmarshal(b, &entries); e != nil {
		return "", e
	}
	for _, v := range entries {
		s := strings.ToLower(v.Transport.Command + " " + strings.Join(v.Transport.Args, " "))
		if v.Name == "jianying" || strings.Contains(s, "jianying-mcp") || strings.Contains(s, "vcut mcp") || strings.Contains(s, "jy mcp") {
			return "保留已有条目 " + v.Name, nil
		}
	}
	cmd := command()
	if cmd.Err != nil {
		return "", cmd.Err
	}
	add := exec.Command("codex", "mcp", "add", "jianying", "--", cmd.Path, cmd.Args[1])
	add.Stderr = os.Stderr
	if e = add.Run(); e != nil {
		return "", e
	}
	return "jianying", nil
}
func install(args []string) (M, error) {
	out := M{}
	var skill, codex bool
	for _, a := range args {
		switch a {
		case "--codex":
			codex = true
		case "--skill":
			skill = true
		default:
			return nil, fmt.Errorf("未知安装选项 %s", a)
		}
	}
	home, e := os.UserHomeDir()
	if e != nil {
		return nil, e
	}
	if connectorOverride() != "" {
		return nil, fmt.Errorf("安装前请清除 VCUT_CONNECTOR_DIR")
	}
	c, err := catalog()
	if err != nil {
		dir := filepath.Join(home, ".local", "share", "vcut", "connector")
		if e = ensureFiles(dir, "", "package.json", "package-lock.json"); e != nil {
			return nil, e
		}
		cmd := exec.Command("npm", "ci", "--ignore-scripts", "--no-fund", "--no-audit", "--registry=https://registry.npmjs.org")
		cmd.Dir = dir
		cmd.Stderr = os.Stderr
		if e = cmd.Run(); e != nil {
			return nil, fmt.Errorf("npm ci %w", e)
		}
		c, e = catalog()
		if e != nil {
			return nil, e
		}
	}
	out["connector"] = c.Version
	if skill {
		if _, e = syncSkill(true); e != nil {
			return nil, e
		}
		out["skill"] = skillDir()
	}
	if codex {
		result, e := register()
		if e != nil {
			return nil, e
		}
		out["mcp"] = result
	}
	return out, nil
}
