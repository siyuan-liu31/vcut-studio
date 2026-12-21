package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

func root() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local", "share", "vcut")
}
func managed(name string) string {
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return filepath.Join(root(), "bin", name)
}
func binary(name string) string {
	if st, e := os.Stat(managed(name)); e == nil && st.Mode().IsRegular() {
		return managed(name)
	}
	return name
}
func installed(path string) string {
	b, e := exec.Command(path, "--version").Output()
	if e != nil {
		return ""
	}
	return strings.TrimPrefix(strings.TrimSpace(string(b)), "vcut ")
}
func newer(a, b string) bool {
	for i, s := range strings.Split(a, ".") {
		parts := strings.Split(b, ".")
		if i >= len(parts) {
			return true
		}
		x, _ := strconv.Atoi(s)
		y, _ := strconv.Atoi(parts[i])
		if x != y {
			return x > y
		}
	}
	return false
}

const cutHost = "https://cutcli.com/releases/bin/latest/"

func fetch(url string, max int64) ([]byte, error) {
	client := http.Client{Timeout: 150 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if req.URL.Scheme != "https" || len(via) > 5 {
			return fmt.Errorf("无效重定向")
		}
		return nil
	}}
	resp, e := client.Get(url)
	if e != nil {
		return nil, e
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	b, e := io.ReadAll(io.LimitReader(resp.Body, max+1))
	if int64(len(b)) > max {
		return nil, fmt.Errorf("文件超限")
	}
	return b, e
}
func latest(name string) (string, error) {
	url := map[string]string{"hf": "https://registry.npmjs.org/hyperframes/latest", "mcp": "https://registry.npmjs.org/@capcut%2fjianying-mcp/latest", "cutcli": cutHost + "version.json", "libtv": "https://api2.liblib.art/api/www/landing-activities/getById?id=240"}[name]
	b, e := fetch(url, 2<<20)
	if e != nil {
		return "", e
	}
	var data M
	if e = json.Unmarshal(b, &data); e != nil {
		return "", e
	}
	if name == "libtv" {
		s := str(obj(data["data"])["linkUrl"])
		if e = json.Unmarshal([]byte(s), &data); e != nil {
			return "", e
		}
	}
	v := str(data["version"])
	if !regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`).MatchString(v) {
		return "", fmt.Errorf("发布渠道未返回有效版本")
	}
	return v, nil
}
func packageBytes(name, v string) ([]byte, error) {
	if name == "cutcli" {
		filename := "cut_cli_" + runtime.GOOS + "_" + runtime.GOARCH
		if runtime.GOOS == "windows" {
			filename += ".exe"
		}
		return fetch(cutHost+filename, 180<<20)
	}
	platform := map[string]string{"darwin/arm64": "macos-arm64", "darwin/amd64": "macos-x64", "windows/amd64": "windows-amd64"}[runtime.GOOS+"/"+runtime.GOARCH]
	if platform == "" {
		return nil, fmt.Errorf("不支持此平台")
	}
	b, e := fetch("https://liblibai-web-static.liblib.cloud/cli/"+v+"/libtv-"+platform+".zip", 120<<20)
	if e != nil {
		return nil, e
	}
	z, e := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if e != nil {
		return nil, e
	}
	for _, f := range z.File {
		if filepath.Base(f.Name) != filepath.Base(managed("libtv")) || f.UncompressedSize64 > 200<<20 {
			continue
		}
		r, e := f.Open()
		if e != nil {
			return nil, e
		}
		defer r.Close()
		return io.ReadAll(r)
	}
	return nil, fmt.Errorf("未找到 libtv")
}
func replaceBinary(dest, v string, data []byte) error {
	dir := filepath.Dir(dest)
	if e := os.MkdirAll(dir, 0755); e != nil {
		return e
	}
	tmp, e := os.MkdirTemp(dir, ".vcut-")
	if e != nil {
		return e
	}
	defer os.RemoveAll(tmp)
	src := filepath.Join(tmp, filepath.Base(dest))
	if e = os.WriteFile(src, data, 0755); e != nil {
		return e
	}
	if installed(src) != v {
		return fmt.Errorf("暂存文件版本核对失败")
	}
	if runtime.GOOS == "windows" {
		if _, e = os.Stat(dest); e == nil {
			backup := dest + "." + uid() + ".old"
			if e = os.Rename(dest, backup); e != nil {
				return e
			}
			if e = os.Rename(src, dest); e != nil {
				os.Rename(backup, dest)
				return e
			}
			os.Remove(backup)
			return nil
		}
	}
	return os.Rename(src, dest)
}
func upgradeMCP(v string) error {
	dir := filepath.Join(root(), "connector")
	stage, e := os.MkdirTemp(root(), "stage-")
	if e != nil {
		return e
	}
	defer os.RemoveAll(stage)
	if e = ensureFiles(stage, "", "package.json", "package-lock.json"); e != nil {
		return e
	}
	cmd := exec.Command("npm", "install", "--no-save", "--ignore-scripts", "--no-audit", "--no-fund", "--registry=https://registry.npmjs.org", "@capcut/jianying-mcp@"+v)
	cmd.Dir = stage
	cmd.Stderr = os.Stderr
	if e = cmd.Run(); e != nil {
		return e
	}
	sub := filepath.Join("node_modules", "@capcut", "jianying-mcp")
	b, e := exec.Command("node", filepath.Join(stage, sub, "bin", "jianying-mcp.cjs"), "--version").Output()
	if e != nil || strings.TrimSpace(string(b)) != v {
		return fmt.Errorf("MCP 版本核验失败")
	}
	if e = os.MkdirAll(dir, 0755); e != nil {
		return e
	}
	old := filepath.Join(root(), "backup-"+uid())
	dst := filepath.Join(dir, "node_modules")
	if _, e = os.Stat(dst); e == nil {
		if e = os.Rename(dst, old); e != nil {
			return e
		}
	}
	if e = os.Rename(filepath.Join(stage, "node_modules"), dst); e != nil {
		os.Rename(old, dst)
		return e
	}
	os.RemoveAll(old)
	return nil
}
func skillDir() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(first(os.Getenv("CODEX_HOME"), filepath.Join(home, ".codex")), "skills", "vcut")
}
func syncSkill(apply bool) (string, error) {
	dest := skillDir()
	names := []string{"SKILL.md", "SKILL.zh-CN.md", "agents/openai.yaml"}
	old := map[string]string{}
	stamp := filepath.Join(dest, ".vcut-hashes.json")
	if b, e := os.ReadFile(stamp); e == nil {
		if e = json.Unmarshal(b, &old); e != nil {
			return "", e
		}
	}
	stage := map[string][]byte{}
	hashes := map[string]string{}
	for _, n := range names {
		b, _ := assets.ReadFile("skills/vcut/" + n)
		hashes[n] = fmt.Sprintf("%x", sha256.Sum256(b))
		curr, e := os.ReadFile(filepath.Join(dest, n))
		if e != nil && !os.IsNotExist(e) {
			return "", e
		}
		if bytes.Equal(curr, b) {
			continue
		}
		if e == nil && fmt.Sprintf("%x", sha256.Sum256(curr)) != old[n] {
			return "modified", fmt.Errorf("已保留本地修改 %s", n)
		}
		stage[n] = b
	}
	if !apply {
		if len(stage) > 0 {
			return "available", nil
		}
		return "current", nil
	}
	for n, b := range stage {
		path := filepath.Join(dest, n)
		if e := os.MkdirAll(filepath.Dir(path), 0755); e != nil {
			return "", e
		}
		if e := os.WriteFile(path, b, 0644); e != nil {
			return "", e
		}
	}
	data, _ := json.Marshal(hashes)
	return "current", os.WriteFile(stamp, data, 0644)
}
func update(a []string) int {
	fs := flag.NewFlagSet("update", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	apply := fs.Bool("apply", false, "")
	only := fs.String("only", "", "")
	from := fs.String("from", "", "")
	if len(a) > 0 && a[0] == "--help" {
		return help([]string{"update"})
	}
	parseErr := fs.Parse(a)
	if *only == "jy" {
		*only = "vcut"
	}
	if parseErr != nil || fs.NArg() != 0 || *only != "" && !contains("vcut mcp skill libtv cutcli hf", *only) || connectorOverride() != "" {
		return problem(2, "E_USAGE", fmt.Errorf("参见 vcut help update，更新不支持 VCUT_CONNECTOR_DIR"))
	}
	if *apply && (*only == "hf" || *only == "mcp") {
		f := "install"
		if *only == "hf" {
			f = "hf-install"
		}
		if c := require(f); c != 0 {
			return c
		}
	}
	result := M{}
	exit := 0
	for _, name := range []string{"skill", "mcp", "cutcli", "libtv", "hf", "vcut"} {
		if *only != "" && *only != name {
			continue
		}
		info := M{}
		result[name] = info
		var err error
		if name == "skill" {
			info["state"], err = syncSkill(*apply)
		} else {
			var local, remote string
			switch name {
			case "vcut":
				local = version
				if *from != "" {
					path, e := filepath.Abs(*from)
					if e != nil {
						return problem(2, "E_USAGE", e)
					}
					raw, probeErr := exec.Command(path, "--version").Output()
					remote = strings.TrimPrefix(strings.TrimSpace(string(raw)), "vcut ")
					if probeErr != nil || !strings.HasPrefix(string(raw), "vcut ") || !regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`).MatchString(remote) {
						remote = ""
						err = fmt.Errorf("无法读取本地 vcut 版本")
					}
				}
			case "hf":
				local = hfVersion()
				remote, err = latest(name)
			case "mcp":
				c, _ := catalog()
				local = c.Version
				remote, err = latest(name)
			default:
				local = installed(binary(name))
				remote, err = latest(name)
			}
			info["current"] = local
			if remote != "" {
				info["latest"] = remote
			}
			if err == nil && remote != "" && newer(remote, local) {
				info["available"] = true
				if *apply {
					switch name {
					case "hf":
						err = upgradeHF(remote)
					case "mcp":
						err = upgradeMCP(remote)
					case "vcut":
						var data []byte
						data, err = os.ReadFile(*from)
						if err == nil {
							var dest string
							dest, err = os.Executable()
							if err == nil {
								err = replaceBinary(dest, remote, data)
							}
						}
						if err == nil && *only == "" {
							path, _ := filepath.Abs(*from)
							cmd := exec.Command(path, "update", "--only", "skill", "--apply")
							err = cmd.Run()
						}
					default:
						var data []byte
						data, err = packageBytes(name, remote)
						if err == nil {
							err = replaceBinary(managed(name), remote, data)
						}
					}
					if err == nil {
						delete(info, "available")
						info["current"] = remote
						info["updated"] = true
					}
				}
			}
		}
		if err != nil {
			exit = 7
			info["error"] = err.Error()
		}
	}
	if exit != 0 {
		result["code"] = "E_UPDATE"
	}
	return emit(result, exit)
}
