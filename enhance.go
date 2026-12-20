package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type clipStats struct {
	Width, Height, Frames int
	FPS, Seconds          float64
	Audio                 bool
}

func rate(s string) float64 {
	n, d, ok := strings.Cut(s, "/")
	v, _ := strconv.ParseFloat(n, 64)
	if ok {
		f, _ := strconv.ParseFloat(d, 64)
		if f <= 0 {
			return 0
		}
		return v / f
	}
	return v
}
func videoStats(p string) (clipStats, error) {
	var r M
	b, e := exec.Command("ffprobe", "-v", "error", "-protocol_whitelist", "file", "-show_entries", "stream=codec_type,width,height,sample_aspect_ratio,field_order,color_transfer,avg_frame_rate,nb_frames,duration:stream_side_data=rotation:format=duration", "-of", "json", p).Output()
	var info clipStats
	if e != nil || json.Unmarshal(b, &r) != nil {
		return info, fmt.Errorf("ffprobe 无法读取视频")
	}
	for _, item := range asList(r["streams"]) {
		s := obj(item)
		if s["codec_type"] == "audio" {
			info.Audio = true
		}
		if s["codec_type"] != "video" || info.Width > 0 {
			continue
		}
		if sar := str(s["sample_aspect_ratio"]); sar != "" && sar != "1:1" && sar != "0:1" {
			return info, fmt.Errorf("仅支持方形像素视频")
		}
		if field := str(s["field_order"]); field != "" && field != "progressive" && field != "unknown" {
			return info, fmt.Errorf("仅支持逐行视频")
		}
		if s["color_transfer"] == "smpte2084" || s["color_transfer"] == "arib-std-b67" {
			return info, fmt.Errorf("当前不处理 HDR")
		}
		for _, v := range asList(s["side_data_list"]) {
			if n, _ := obj(v)["rotation"].(float64); n != 0 {
				return info, fmt.Errorf("请先处理视频旋转标记")
			}
		}
		info.Width, _ = strconv.Atoi(fmt.Sprint(s["width"]))
		info.Height, _ = strconv.Atoi(fmt.Sprint(s["height"]))
		info.Frames, _ = strconv.Atoi(str(s["nb_frames"]))
		info.Seconds, _ = seconds(first(s["duration"], obj(r["format"])["duration"]))
		info.FPS = rate(str(s["avg_frame_rate"]))
	}
	if info.Width <= 0 || info.Height <= 0 || info.FPS <= 0 || info.Seconds <= 0 {
		return info, fmt.Errorf("无效视频参数")
	}
	return info, nil
}
func (c clipStats) verify(w, h int, fps, duration float64) error {
	if c.Width != w || c.Height != h || math.Abs(c.Seconds-duration) > 0.5/fps+0.001 || math.Abs(c.FPS-fps) > 0.002 || c.Frames != int(math.Round(duration*fps)) || c.Audio {
		return fmt.Errorf("输出校验不符，实测 %+v", c)
	}
	return nil
}
func engineProcess(cmd *exec.Cmd, log string) error {
	f, e := os.OpenFile(log, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	defer f.Close()
	cmd.Stderr = f
	cmd.Stdout = f
	if e = cmd.Run(); e != nil {
		return fmt.Errorf("%s 执行异常 %w", filepath.Base(cmd.Path), e)
	}
	return nil
}

func enhance(a []string) int {
	op := a[0]
	if len(a) == 1 {
		return help([]string{"enhance"})
	}
	if len(a) < 3 {
		return problem(2, "E_USAGE", fmt.Errorf("需要输入和输出路径"))
	}
	f := flag.NewFlagSet(op, flag.ContinueOnError)
	f.SetOutput(io.Discard)
	sv := f.String("svfi-preset", filepath.Join(olsHome(), "SVFI.ini"), "")
	tp := f.String("topaz-preset", "", "")
	keep := f.Bool("keep-work", false, "")
	run := f.Bool("run", false, "")
	mute := f.Bool("mute", false, "")
	engine := f.String("engine", "legacy", "")
	style := f.String("style", "unknown", "")
	strength := f.String("strength", "", "")
	fps := f.String("fps", "", "")
	var timing retimeOptions
	f.StringVar(&timing.motion, "motion", "", "")
	f.BoolVar(&timing.reverse, "bidirectional", false, "")
	f.BoolVar(&timing.draft, "draft", false, "")
	f.StringVar(&timing.curve, "curve", "", "")
	f.StringVar(&timing.frames, "frames", "", "")
	f.StringVar(&timing.speed, "speed", "", "")
	if e := f.Parse(a[3:]); e != nil || f.NArg() != 0 {
		return problem(2, "E_USAGE", fmt.Errorf("见 vcut help enhance"))
	}
	wrongFlag := *engine != "legacy" && *engine != "anime"
	f.Visit(func(v *flag.Flag) {
		if *engine == "anime" {
			if contains("svfi-preset topaz-preset", v.Name) || op == "upscale" && contains("fps speed curve frames motion bidirectional draft", v.Name) || op == "interpolate" && v.Name == "strength" || op != "interpolate" && v.Name == "draft" || v.Value.String() == "" {
				wrongFlag = true
			}
		} else if contains("fps style strength speed curve frames motion bidirectional draft", v.Name) {
			wrongFlag = true
		}
		if op == "upscale" && v.Name == "svfi-preset" || op == "interpolate" && v.Name == "topaz-preset" {
			wrongFlag = true
		}
	})
	if wrongFlag {
		return problem(2, "E_USAGE", fmt.Errorf("参数与引擎或命令不匹配"))
	}
	input, e := filepath.Abs(a[1])
	if e != nil || !regular(input) {
		return problem(2, "E_USAGE", fmt.Errorf("需要本地视频"))
	}
	dest, e := filepath.Abs(a[2])
	if e != nil || strings.ToLower(filepath.Ext(dest)) != ".mp4" {
		return problem(2, "E_USAGE", fmt.Errorf("输出需要 .mp4"))
	}
	if _, e = os.Lstat(dest); !os.IsNotExist(e) {
		return problem(2, "E_EXISTS", fmt.Errorf("目标存在或不可访问，未覆盖"))
	}
	feature := map[string]string{"enhance": "enhance", "upscale": "topaz", "interpolate": "svfi"}[op]
	if *engine == "anime" {
		feature = "media"
	}
	if code := require(feature); code != 0 {
		return code
	}
	info, e := videoStats(input)
	if e != nil {
		return problem(11, "E_MEDIA", e)
	}
	if info.Audio && !*mute {
		return problem(2, "E_USAGE", fmt.Errorf("当前版本为静音画质测试，含音轨输入需 --mute"))
	}
	if *engine == "anime" {
		c, e := planAnimeWithTiming(op, *style, *strength, *fps, info, timing, input)
		if e != nil {
			return problem(2, "E_USAGE", e)
		}
		if ok, hint := animeCheck(c.dependencies()); !ok {
			return emit(M{"code": "E_DEP", "missing": M{"anime": hint}, "sent": false}, 9)
		}
		return runAnime(c, info, input, dest, *run, *keep)
	}
	var cfg map[string]string
	var topaz *upscalePlan
	details := M{"operation": op, "input": info, "output": dest, "silent": true}
	if op != "interpolate" {
		topaz, e = topazPlan(*tp, info)
		if e != nil {
			return problem(14, "E_TOPAZ", e)
		}
		details["topaz"] = topaz
	}
	target := info.FPS
	if op != "upscale" {
		cfg, e = readSVFI(*sv)
		if e != nil {
			return problem(15, "E_SVFI", e)
		}
		if !regular(filepath.Join(svfiRoot(), "models", "vfi", "rife", "models", cfg["vfi_model"], "flownet.pkl")) {
			return emit(M{"code": "E_DEP", "missing": M{"svfi": "请在 SVFI 中安装 RIFE 模型 " + cfg["vfi_model"]}, "sent": false}, 9)
		}
		if strings.Contains(cfg["version"], "Community") {
			details["notice"] = "SVFI 社区版预设，请核对输出商用限制"
		}
		target = rate(cfg["target_fps"])
		if target <= info.FPS {
			return problem(2, "E_USAGE", fmt.Errorf("目标帧率必须高于输入"))
		}
		details["svfi"] = M{"model": cfg["vfi_model"], "fps": target, "sceneOff": cfg["is_no_scdet"], "scene": cfg["scdet_threshold"], "dedup": cfg["remove_dup_mode"], "iterations": cfg["vfi_forw_dedup_iter"], "useCRF": cfg["use_crf"], "crf": cfg["render_crf"]}
	}
	if !*run {
		details["state"] = "dry_run"
		return emit(details, 0)
	}
	work, e := os.MkdirTemp(filepath.Dir(dest), ".vcut-enhance-")
	if e != nil {
		return problem(11, "E_MEDIA", e)
	}
	fail := func(code int, key string, err error) int {
		details["code"] = key
		details["message"] = err.Error()
		details["work"] = work
		return emit(details, code)
	}
	path := input
	w, h := info.Width, info.Height
	if topaz != nil {
		start := time.Now()
		path, e = topaz.render(input, work)
		if e != nil {
			return fail(14, "E_TOPAZ", e)
		}
		w, h = topaz.Width, topaz.Height
		r, err := videoStats(path)
		if err == nil {
			err = r.verify(w, h, info.FPS, info.Seconds)
		}
		if err != nil {
			return fail(14, "E_TOPAZ", err)
		}
		details["upscaleSeconds"] = int(time.Since(start).Seconds())
	}
	if cfg != nil {
		start := time.Now()
		path, e = interpolateFile(path, work, cfg, info.FPS)
		if e != nil {
			return fail(15, "E_SVFI", e)
		}
		svfiNotices(filepath.Join(work, "svfi.log"), details)
		details["interpolationSeconds"] = int(time.Since(start).Seconds())
	}
	result, e := videoStats(path)
	if e == nil {
		e = result.verify(w, h, target, info.Seconds)
	}
	if e != nil {
		return fail(6, "E_FILE", e)
	}
	if e = os.Link(path, dest); e != nil {
		return fail(6, "E_FILE", e)
	}
	details["result"] = result
	if *keep || os.RemoveAll(work) != nil {
		details["work"] = work
	}
	return emit(details, 0)
}
