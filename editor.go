package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const editorHelp = `vcut editor [set auto|jianying|capcut|local]
只为 timeline export 选择输出，旧命令保持原义。只读检查连接器与授权文件，无网络请求。
自动选择唯一已配置端。都有时需指定后缀或首选项，都没有时使用本地 MP4。后缀优先。`

var timelineSuffix = map[string]string{"jianying": ".otioz", "capcut": ".stdraft.json", "local": ".mp4"}

func editorPath() (string, error) {
	d, e := os.UserConfigDir()
	if e != nil {
		return "", e
	}
	return filepath.Join(d, "vcut", "editor"), nil
}
func editorPreference() (string, error) {
	path, e := editorPath()
	if e != nil {
		return "", e
	}
	b, e := os.ReadFile(path)
	if os.IsNotExist(e) {
		return "auto", nil
	}
	if e != nil {
		return "", e
	}
	v := strings.TrimSpace(string(b))
	if v != "auto" && timelineSuffix[v] == "" {
		return "", errors.New("无效编辑器配置，使用 vcut editor set auto 重设")
	}
	return v, nil
}
func saveEditor(v string) error {
	if v != "auto" && timelineSuffix[v] == "" {
		return errors.New("参见 vcut help editor")
	}
	path, e := editorPath()
	if e != nil {
		return e
	}
	if e = os.MkdirAll(filepath.Dir(path), 0700); e != nil {
		return e
	}
	f, e := os.CreateTemp(filepath.Dir(path), ".editor-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	_, e = f.WriteString(v + "\n")
	if ce := f.Close(); e != nil {
		return e
	} else if ce != nil {
		return ce
	}
	return os.Rename(f.Name(), path)
}
func chooseEditor(pref string, jy, cc bool) string {
	switch {
	case pref != "auto":
		return pref
	case jy && cc:
		return "choose"
	case jy:
		return "jianying"
	case cc:
		return "capcut"
	default:
		return "local"
	}
}
func editorStatus() (M, error) {
	pref, e := editorPreference()
	if e != nil {
		return nil, e
	}
	jy := regular(filepath.Join(connector(), "bin", "jianying-mcp.cjs"))
	cc := ccHasCredentials()
	return M{"preference": pref, "selected": chooseEditor(pref, jy, cc), "jianyingConnector": jy, "capcutCredentials": cc}, nil
}
func editorCommand(a []string) int {
	if len(a) > 0 {
		if a[0] == "--help" || a[0] == "help" {
			return help([]string{"editor"})
		}
		if len(a) != 2 || a[0] != "set" {
			return problem(2, "E_USAGE", errors.New("参见 vcut help editor"))
		}
		if e := saveEditor(a[1]); e != nil {
			return problem(2, "E_EDITOR", e)
		}
	}
	status, e := editorStatus()
	if e != nil {
		return problem(2, "E_EDITOR", e)
	}
	return emit(status, 0)
}

func timelineTarget(path string) (string, string, error) {
	for k, suffix := range timelineSuffix {
		if strings.HasSuffix(strings.ToLower(path), suffix) {
			return k, path, nil
		}
	}
	if filepath.Ext(path) != "" {
		return "", "", fmt.Errorf("需要 .otioz、.stdraft.json、.mp4 或无后缀输出名")
	}
	s, e := editorStatus()
	if e != nil {
		return "", "", e
	}
	k := str(s["selected"])
	if k == "choose" {
		return "", "", errors.New("已配置两个编辑器，请指定输出后缀或 vcut editor set")
	}
	return k, path + timelineSuffix[k], nil
}
