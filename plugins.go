package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

func hfDir() string { return filepath.Join(root(), "hyperframes") }
func hfEntry(dir string) string {
	return filepath.Join(dir, "node_modules", "hyperframes", "bin", "hyperframes.mjs")
}
func hfVersion() string {
	b, e := os.ReadFile(filepath.Join(hfDir(), "node_modules", "hyperframes", "package.json"))
	var meta M
	if e != nil || json.Unmarshal(b, &meta) != nil || !regular(hfEntry(hfDir())) {
		return ""
	}
	return str(meta["version"])
}
func regular(p string) bool { st, e := os.Stat(p); return e == nil && st.Mode().IsRegular() }
func upgradeHF(v string) error {
	if err := os.MkdirAll(root(), 0755); err != nil {
		return err
	}
	stage, e := os.MkdirTemp(root(), "hf-")
	if e != nil {
		return e
	}
	defer os.RemoveAll(stage)
	if e = os.WriteFile(filepath.Join(stage, "package.json"), []byte(`{"private":true}`), 0644); e != nil {
		return e
	}
	cmd := exec.Command("npm", "install", "--ignore-scripts", "--no-fund", "--no-audit", "--save-exact", "--registry=https://registry.npmjs.org", "hyperframes@"+v)
	cmd.Dir = stage
	cmd.Stderr = os.Stderr
	if e = cmd.Run(); e != nil {
		return e
	}
	check := exec.Command("node", hfEntry(stage), "--version")
	check.Dir = stage
	out, e := check.Output()
	if e != nil || strings.TrimSpace(string(out)) != v {
		return fmt.Errorf("HyperFrames 版本校验失败")
	}
	backup := filepath.Join(root(), "hf-previous-"+uid())
	_, statErr := os.Stat(hfDir())
	if statErr == nil {
		if e = os.Rename(hfDir(), backup); e != nil {
			return e
		}
	}
	if e = os.Rename(stage, hfDir()); e != nil {
		if statErr == nil {
			os.Rename(backup, hfDir())
		}
		return e
	}
	return nil
}

var features = map[string]string{

	"voice":   "ffmpeg ffprobe seed-vc",
	"animate": "ffmpeg ffprobe libx264 mado",
	"vision":  "ffmpeg ffprobe vision",
	"color":   "ffmpeg ffprobe lut3d haldclut libx264 lutrgb gblur blend unsharp noise vignette lutyuv",
	"anime":   "ffmpeg ffprobe anime", "topaz": "ffprobe topaz", "svfi": "ffprobe svfi", "enhance": "ffprobe topaz svfi",
	"sttn": "sttn-auto sttn-det", "sttn-auto": "sttn-auto", "sttn-det": "sttn-det",
	"repair": "ffmpeg ffprobe repair-video", "raft": "raft",
	"ocr": "ffmpeg ffprobe swift-vision", "lama": "lama",
	"local": "", "visual": "ffmpeg ffprobe",
	"clips": "python3 manjian", "asset": "assetctl", "quark": "node quarkclouddrive",
	"otioz": "ffprobe", "capcut": "", "capcut-upload": "capcut-upload", "editor": "node connector", "hf": "node22 hf ffmpeg ffprobe", "media": "ffmpeg ffprobe", "probe": "ffprobe",
	"cutcli": "cutcli", "libtv": "libtv", "install": "node npm", "codex": "codex", "hf-install": "node22 npm",
}

func requirement(name string) (bool, string) {
	path := binary(name)
	switch name {
	case "capcut-upload":
		return ccUploaderReady(), "需要 Node.js 18+ 和 vcut capcut upload-setup --execute"
	case "haldclut":
		detail, err := exec.Command("ffmpeg", "-hide_banner", "-h", "filter=haldclut").CombinedOutput()
		_, sync, ok := strings.Cut(string(detail), "ts_sync_mode")
		return err == nil && ok && contains(sync, "nearest"), "动态调色需要支持 haldclut 的 ts_sync_mode=nearest 的 FFmpeg"
	case "lut3d", "libx264", "libx264rgb", "lutrgb", "gblur", "blend", "unsharp", "noise", "vignette", "lutyuv":
		option := "-filters"
		if name == "libx264" || name == "libx264rgb" {
			option = "-encoders"
		}
		output, e := exec.Command("ffmpeg", "-hide_banner", option).Output()
		return e == nil && contains(string(output), name), "请安装含 " + name + " 的 FFmpeg"
	case "sttn-auto", "sttn-det":
		return sttnCheck(name)
	case "raft":
		return raftCheck()
	case "repair-video":
		return videoRepairCheck()
	case "lama":
		return lamaCheck()
	case "swift-vision":
		return runtime.GOOS == "darwin" && exec.Command("swift", "--version").Run() == nil, "安装 macOS Swift 和 Vision 支持"
	case "seed-vc":
		return voiceCheck()
	case "mado":
		return animateCheck()
	case "vision":
		return visionCheck()
	case "anime":
		return animeCheck("enhance")
	case "topaz":
		_, err := exec.LookPath(topazBin())
		return err == nil && regular(filepath.Join(topazModels(), "prob-4.json")), "安装 macOS Topaz Video AI 7，在应用内准备 Proteus v4，VCUT_TOPAZ_DIR 可指定 .app/Contents"
	case "svfi":
		_, err := exec.LookPath(filepath.Join(olsHome(), "one_line_shot_args"))
		root := svfiRoot()
		st, e := os.Stat(filepath.Join(root, "models", "vfi", "rife", "models"))
		return err == nil && root != "" && e == nil && st.IsDir(), "在 Mac 用 Steam 安装并启动 SVFI，准备 RIFE 模型，检查 VCUT_OLS_DIR 和 VCUT_SVFI_ROOT"
	case "python3":
		v := strings.TrimPrefix(installed("python3"), "Python ")
		return v != "" && !newer("3.10.0", v), "安装 Python 3.10+，将 python3 加入 PATH"
	case "manjian":
		return regular(filepath.Join(clipHome(), "manjian", "search.py")) && regular(filepath.Join(clipHome(), "manjian", "similar.py")), "VCUT_MANJIAN_HOME 指向可信漫剪工作室代码目录，MANJIAN_ROOT 指向已有素材清单目录"
	case "assetctl":
		_, e := exec.LookPath(path)
		return e == nil, "从可信创作资产库安装 assetctl 并加入 PATH"
	case "quarkclouddrive":
		_, e := exec.LookPath(name)
		return regular(quarkScript()) || e == nil, "安装夸克网盘官方 quarkclouddrive Skill，运行其 scripts/install.sh"
	}
	if name == "node" || name == "node22" {
		minV := "18.17.0"
		if name == "node22" {
			minV = "22.19.0"
		}
		v := strings.TrimPrefix(installed("node"), "v")
		return v != "" && !newer(minV, v), "Node.js >= " + minV + " (https://nodejs.org/)"
	}
	if name == "hf" {
		return hfVersion() != "", "vcut update --only hf --apply"
	}
	if name == "connector" {
		return regular(filepath.Join(connector(), "bin", "jianying-mcp.cjs")) && regular(filepath.Join(connector(), "runtime", "mcp-catalog.json")), "vcut install"
	}
	fixes := map[string]string{"npm": "安装含 npm 的 Node.js", "libtv": "vcut update --only libtv --apply", "cutcli": "vcut update --only cutcli --apply", "codex": "安装 Codex CLI 并加入 PATH"}
	if name == "ffmpeg" || name == "ffprobe" {
		fixes[name] = "安装 FFmpeg 和 ffprobe 并加入 PATH"
		if runtime.GOOS == "darwin" {
			fixes[name] = "brew install ffmpeg"
		} else if runtime.GOOS == "windows" {
			fixes[name] = "winget install Gyan.FFmpeg"
		}
	}
	_, err := exec.LookPath(path)
	return err == nil, fixes[name]
}
func missing(featuresToCheck ...string) M {
	hints := M{}
	checked := map[string]bool{}
	for _, f := range featuresToCheck {
		for _, n := range strings.Fields(features[f]) {
			if checked[n] {
				continue
			}
			checked[n] = true
			if ok, hint := requirement(n); !ok {
				hints[n] = hint
			}
		}
	}
	if hints["node22"] != nil {
		delete(hints, "node")
	}
	return hints
}
func require(f ...string) int {
	if m := missing(f...); len(m) > 0 {
		return emit(M{"code": "E_DEP", "features": f, "missing": m, "sent": false}, 9)
	}
	return 0
}
func deps(args []string) int {
	if len(args) == 0 {
		args = []string{"editor", "hf", "media", "cutcli", "libtv", "clips", "asset", "quark"}
	}
	for _, f := range args {
		if _, ok := features[f]; !ok {
			return problem(2, "E_USAGE", fmt.Errorf("参见 vcut help deps"))
		}
	}
	if code := require(args...); code != 0 {
		return code
	}
	return emit(M{"ready": args}, 0)
}
func plugins() int {
	return emit(M{"voice": M{"command": "voice convert", "engine": "seed-vc", "ready": len(missing("voice")) == 0}, "enhance": M{"anime": len(missing("anime")) == 0, "topaz": len(missing("topaz")) == 0, "svfi": len(missing("svfi")) == 0}, "search": []string{"local", "clips", "asset", "quark"}, "assetctl": assetVersion(), "editor": "jianying MCP", "capcut": M{"transport": "https", "command": "capcut doctor"}, "hf": hfVersion(), "media": "ffmpeg/ffprobe", "cutcli": installed(binary("cutcli")), "libtv": installed(binary("libtv")), "codexOnly": []string{"video-tool:video-understanding"}, "missing": missing("editor", "hf", "media", "libtv", "cutcli", "clips", "asset", "quark")}, 0)
}

const hfCommands = "init info compositions timeline lint check snapshot preview render media-treatment grade-compare keyframes compare"

func hyperframes(a []string) int {
	if len(a) == 0 || a[0] == "--help" {
		return help([]string{"hf"})
	}
	if !contains(hfCommands, a[0]) && a[0] != "--version" {
		return problem(2, "E_USAGE", fmt.Errorf("可用命令 %s", hfCommands))
	}
	if c := require("hf"); c != 0 {
		return c
	}
	// Only run the managed package. Never resolve npx against a received project.
	entry := hfEntry(hfDir())
	if !contains("lint check", a[0]) || len(a) > 2 || len(a) == 2 && strings.HasPrefix(a[1], "-") {
		return passthrough(exec.Command("node", append([]string{entry}, a...)...))
	}
	out, e := exec.Command("node", append(append([]string{entry}, a...), "--json")...).Output()
	var r M
	if json.Unmarshal(out, &r) != nil || r == nil {
		if e == nil {
			e = fmt.Errorf("无法解析工程检查 JSON")
		}
		return problem(10, "E_HF", e)
	}
	info := pick(r, "ok", "errorCount", "warningCount", "infoCount")
	list := asList(r["findings"])
	if a[0] == "check" {
		info["browserSkipped"] = r["browserSkipped"]
		for _, k := range strings.Fields("lint runtime layout motion contrast craft audio") {
			sub := obj(r[k])
			if sub["ok"] == false {
				info[k] = pick(sub, "errorCount", "warningCount")
			}
			list = append(list, asList(sub["findings"])...)
		}
		if file := obj(r["saved"])["report"]; file != nil {
			info["report"] = file
		}
	}
	summary := []M{}
	for _, f := range list {
		if len(summary) == 5 {
			break
		}
		summary = append(summary, pick(obj(f), "severity", "code", "message", "elementId", "file"))
	}
	if len(summary) > 0 {
		info["findings"] = summary
	}
	if len(list) > len(summary) {
		info["omitted"] = len(list) - len(summary)
	}
	if e != nil || r["ok"] != true {
		info["code"] = "E_HF"
		return emit(info, 10)
	}
	return emit(info, 0)
}
