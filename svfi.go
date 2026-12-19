package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

func olsHome() string {
	home, _ := os.UserHomeDir()
	return first(os.Getenv("VCUT_OLS_DIR"), filepath.Join(home, "Library", "Application Support", "SVFI", "OLS"))
}
func svfiRoot() string {
	if v := os.Getenv("VCUT_SVFI_ROOT"); v != "" {
		return v
	}
	home, _ := os.UserHomeDir()
	dirs, _ := filepath.Glob("/Volumes/*/SteamLibrary/steamapps/common/SVFI")
	for _, dir := range append([]string{filepath.Join(home, "Library", "Application Support", "Steam", "steamapps", "common", "SVFI")}, dirs...) {
		if st, e := os.Stat(filepath.Join(dir, "models", "vfi")); e == nil && st.IsDir() {
			return dir
		}
	}
	return ""
}

var iniKey = regexp.MustCompile("^[a-z0-9_]+$")
var rifeModel = regexp.MustCompile("^[a-zA-Z0-9_-][a-zA-Z0-9._-]*$")

// Only accept single-job OLS configs. Never copy the GUI queue into a new job.
func readSVFI(path string) (map[string]string, error) {
	b, e := os.ReadFile(path)
	if e != nil {
		return nil, e
	}
	cfg := map[string]string{}
	for _, line := range strings.Split(strings.TrimPrefix(string(b), "\ufeff"), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || line == "[General]" || strings.HasPrefix(line, ";") || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		if !ok || !iniKey.MatchString(k) {
			return nil, fmt.Errorf("需要 SVFI 单任务 INI")
		}
		if strings.HasPrefix(k, "gui_") {
			continue
		}
		if _, exists := cfg[k]; exists {
			return nil, fmt.Errorf("重复的 INI 参数 %s", k)
		}
		cfg[k] = v
	}
	if cfg["vfi_algo"] != "rife" || !rifeModel.MatchString(cfg["vfi_model"]) || cfg["use_sr"] != "false" || cfg["is_render_slow_motion"] != "false" || cfg["render_customized"] != "" || cfg["decode_customized"] != "" {
		return nil, fmt.Errorf("需要无自定义编解码、关闭慢动作和超分的 RIFE 预设")
	}
	for _, k := range strings.Fields("is_crop is_auto_crop is_pad_crop is_test_mode use_vspipe_decode use_full_vspipe_workflow") {
		if cfg[k] == "true" {
			return nil, fmt.Errorf("请关闭 %s", k)
		}
	}
	fps, e := strconv.ParseFloat(cfg["target_fps"], 64)
	if e != nil || !(fps > 0 && fps <= 240) {
		return nil, fmt.Errorf("无效的 SVFI 目标帧率")
	}
	return cfg, nil
}

func writeJob(cfg map[string]string, path, out string, rate float64) error {
	m := map[string]string{}
	for k, v := range cfg {
		if !strings.HasPrefix(k, "gui_") {
			m[k] = v
		}
	}
	for k, v := range map[string]string{
		"app_dir": olsHome(), "output_dir": out, "dump_dir": "", "after_mission": "0", "input_fps": strconv.FormatFloat(rate, 'f', -1, 64),
		"interp_start": "-1", "is_preview_args": "false", "is_preview_imgs": "false", "is_scdet_output": "false", "input_start_frame": "-1", "input_end_frame": "-1", "input_start_point": "00:00:00", "input_end_point": "00:00:00",
		"is_surveillance_enabled": "false", "is_surveillance_folder": "false", "is_surveillance_render_only": "false", "scene_list_path": "",
		"is_save_subs": "false", "is_save_audio": "false", "is_encode_audio": "false", "is_loop": "false", "is_img_output": "false",
		"use_clear_inputs": "false", "is_keep_cache": "false", "use_global_settings": "false", "output_ext": "mp4", "is_rude_exit": "false",
		"custom_output_pattern": "{INPUT}-{FPS}_{TASKID}{EXT}", "no_concat": "false", "output_chunk_cnt": "-1", "output_end_chunk_cnt": "-1",
	} {
		m[k] = v
	}
	var keys []string
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	b.WriteString("[General]\n")
	for _, k := range keys {
		if strings.ContainsAny(m[k], "\r\n") {
			return fmt.Errorf("路径包含换行")
		}
		fmt.Fprintf(&b, "%s=%s\n", k, m[k])
	}
	return os.WriteFile(path, []byte(b.String()), 0600)
}

func interpolateFile(input, work string, cfg map[string]string, rate float64) (string, error) {
	dir := filepath.Join(work, "svfi")
	if e := os.Mkdir(dir, 0700); e != nil {
		return "", e
	}
	id := strconv.FormatInt(time.Now().UnixMilli(), 10)
	ini := filepath.Join(work, "SVFI_Config_"+id+".ini")
	if e := writeJob(cfg, ini, dir, rate); e != nil {
		return "", e
	}
	cmd := exec.Command(filepath.Join(olsHome(), "one_line_shot_args"), "-i", input, "--config", ini, "-t", id)
	cmd.Dir = olsHome()
	if base := svfiRoot(); base != "" {
		cmd.Env = append(os.Environ(), "SVFI_INSTALL_ROOT="+base, "SVFI_MODELS_DIR="+filepath.Join(base, "models"))
	}
	if e := engineProcess(cmd, filepath.Join(work, "svfi.log")); e != nil {
		return "", e
	}
	files, e := os.ReadDir(dir)
	if e != nil {
		return "", e
	}
	var videos []string
	for _, f := range files {
		if f.Type().IsRegular() && strings.EqualFold(filepath.Ext(f.Name()), ".mp4") {
			videos = append(videos, filepath.Join(dir, f.Name()))
		}
	}
	if len(videos) != 1 {
		return "", fmt.Errorf("SVFI 返回 %d 个候选视频，请核查任务日志", len(videos))
	}
	return videos[0], nil
}

// OLS writes the license notice at exit. Read only the ends of large progress logs.
func svfiNotices(log string, details M) {
	f, e := os.Open(log)
	if e != nil {
		return
	}
	defer f.Close()
	st, e := f.Stat()
	if e != nil {
		return
	}
	buf := make([]byte, 8192)
	n, _ := f.ReadAt(buf, 0)
	if bytes.Contains(buf[:n], []byte("Color Space is unknown")) {
		details["colorWarning"] = "色彩空间未标注，请核对颜色"
	}
	n, _ = f.ReadAt(buf, max(0, st.Size()-int64(len(buf))))
	if bytes.Contains(buf[:n], []byte("Commercial Use of SVFI's Output is Strictly PROHIBITED")) {
		details["notice"] = "SVFI 提示本次输出禁止商用，详见其 EULA"
	}
}
