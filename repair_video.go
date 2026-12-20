package main

import (
	"bytes"
	_ "embed"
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
)

//go:embed repair_video.py
var videoRepairWorker string

//go:embed repair_sttn.py
var sttnWorker string

type videoOptions struct {
	LowMemory                                         bool
	Target, Source, Method, Mask, Tracks, Flow, Model string
	Cuts                                              []int
	ROI, Protect                                      []int
	Start, End, SampleFPS                             float64
	Run                                               bool
}

func parseRect(s string) ([]int, error) {
	if s == "" {
		return nil, nil
	}
	if !roiSpec.MatchString(s) {
		return nil, fmt.Errorf("区域格式 x,y,w,h")
	}
	var v []int
	for _, t := range strings.Split(s, ",") {
		n, e := strconv.ParseInt(t, 10, 32)
		if e != nil {
			return nil, e
		}
		v = append(v, int(n))
	}
	return v, nil
}

func videoPlan(args []string) (videoOptions, string, error) {
	var o videoOptions
	bad := func(msg string) (videoOptions, string, error) {
		return o, "", fmt.Errorf("%s，参见 vcut help repair", msg)
	}
	if len(args) < 3 || !contains("subtitles watermark both", args[0]) {
		return bad("缺少修复目标或文件")
	}
	f := flag.NewFlagSet("repair", flag.ContinueOnError)
	f.SetOutput(io.Discard)
	o.Target = args[0]
	f.StringVar(&o.Model, "model", "auto", "")
	cuts := f.String("cuts", "", "")
	f.StringVar(&o.Flow, "flow", "auto", "")
	roi := f.String("roi", "", "")
	protect := f.String("protect", "", "")
	f.Float64Var(&o.Start, "start", 0, "")
	f.Float64Var(&o.End, "end", 0, "")
	f.Float64Var(&o.SampleFPS, "sample-fps", 4, "")
	f.StringVar(&o.Mask, "mask", "text", "")
	f.StringVar(&o.Method, "method", "auto", "")
	f.StringVar(&o.Tracks, "tracks", "auto", "")
	f.BoolVar(&o.LowMemory, "low-memory", false, "")
	f.BoolVar(&o.Run, "run", false, "")
	if f.Parse(args[3:]) != nil || f.NArg() != 0 {
		return bad("无效选项")
	}
	if !contains("auto temporal spatial lama", o.Method) || !contains("text box", o.Mask) || !contains("auto keep drop", o.Tracks) {
		return bad("未知修复方法、遮罩或字幕轨选项")
	}
	if o.Start < 0 || o.End < 0 || o.End != 0 && o.End <= o.Start || o.SampleFPS < 1 || o.SampleFPS > 30 || math.IsNaN(o.Start+o.End+o.SampleFPS) || math.IsInf(o.Start+o.End+o.SampleFPS, 0) {
		return bad("时间范围或取样率错误")
	}
	if !contains("auto base lama sttn-auto sttn-det", o.Model) {
		return bad("未知模型，可用 auto、base、lama、sttn-auto 或 sttn-det")
	}
	if o.Model == "lama" {
		if o.Method != "auto" && o.Method != "lama" {
			return bad("--model lama 与指定方法冲突")
		}
		o.Method = "lama"
	}
	if strings.HasPrefix(o.Model, "sttn-") {
		if o.Method != "auto" || o.Flow != "auto" {
			return bad("指定 STTN 时请省略 --flow 和 --method")
		}
		if o.Model == "sttn-auto" && o.Target != "subtitles" {
			return bad("sttn-auto 只适用于对白，水印请选择 sttn-det")
		}
	}
	if !contains("auto classic raft off", o.Flow) || o.Method == "temporal" && o.Flow == "off" || o.Flow == "raft" && o.Method != "auto" {
		return bad("检查 --flow。raft 需配合 --method auto，off 不与 temporal 混用")
	}
	last := 0
	if *cuts != "" {
		for _, item := range strings.Split(*cuts, ",") {
			n, e := strconv.Atoi(item)
			if e != nil || n <= last {
				return bad("--cuts 应为按递增顺序列出的新镜头首帧号，大于 0")
			}
			o.Cuts = append(o.Cuts, n)
			last = n
		}
	}
	var err error
	if o.ROI, err = parseRect(*roi); err != nil {
		return bad(err.Error())
	}
	if o.Protect, err = parseRect(*protect); err != nil {
		return bad(err.Error())
	}
	if o.Mask == "box" && o.ROI == nil {
		return bad("整块修复必须指定 --roi")
	}
	if o.Tracks == "auto" {
		o.Tracks = "keep"
		if o.Target != "watermark" && o.ROI == nil && o.Start == 0 && o.End == 0 && o.Protect == nil {
			o.Tracks = "drop"
		}
	}
	o.Source, err = filepath.Abs(args[1])
	if err != nil || !regular(o.Source) {
		return bad("需要本地视频")
	}
	dst, e := filepath.Abs(args[2])
	if e != nil || !contains(".mp4 .mkv .mov", strings.ToLower(filepath.Ext(dst))) {
		return bad("输出须为 MP4、MOV 或 MKV")
	}
	if _, e = os.Lstat(dst); !os.IsNotExist(e) {
		return bad("目标存在或不可访问，未覆盖")
	}
	return o, dst, nil
}

func videoRepairCheck() (bool, string) {
	p := repairPython()
	return filepath.IsAbs(p) && regular(p) && exec.Command(p, "-I", "-B", "-c", "import cv2,numpy,av; av.codec.Codec('libx264','w')").Run() == nil, "安装修复环境及 PyAV，见 docs/repair.md"
}
func repairVideo(args []string) int {
	o, dst, e := videoPlan(args)
	if e != nil {
		return problem(2, "E_USAGE", e)
	}
	deps := []string{"repair"}
	if o.ROI == nil {
		deps = append(deps, "ocr")
	}
	if strings.HasPrefix(o.Model, "sttn-") {
		deps = append(deps, o.Model)
	} else if o.Method == "auto" || o.Method == "lama" {
		deps = append(deps, "lama")
	}
	if o.Flow == "raft" {
		deps = append(deps, "raft")
	}
	if n := require(deps...); n != 0 {
		return n
	}
	fail := func(e error) int { return problem(11, "E_REPAIR", e) }
	dir, e := os.MkdirTemp(filepath.Dir(dst), ".vcut-repair-")
	if e != nil {
		return fail(e)
	}
	defer os.RemoveAll(dir)
	for name, data := range map[string]string{"repair_sttn.py": sttnWorker, "scan.swift": repairVision, "repair_lama.py": repairLaMa, "repair_video.py": videoRepairWorker} {
		if e = os.WriteFile(filepath.Join(dir, name), []byte(data), 0600); e != nil {
			return fail(e)
		}
	}
	tmp := filepath.Join(dir, "fixed"+strings.ToLower(filepath.Ext(dst)))
	opts, _ := json.Marshal(o)
	cmd := exec.Command(repairPython(), "-I", "-B", filepath.Join(dir, "repair_video.py"), filepath.Join(root(), "repair", "big-lama.pt"), tmp)
	cmd.Stdin = bytes.NewReader(opts)
	var log bytes.Buffer
	cmd.Stderr = &log
	b, e := cmd.Output()
	if e != nil {
		return fail(fmt.Errorf("%w %s", e, log.String()[max(0, log.Len()-1500):]))
	}
	var result M
	if e = json.Unmarshal(b, &result); e != nil {
		return fail(e)
	}
	result["plan"] = o
	result["output"] = dst
	if o.Run {
		tags, e := compareTags(o.Source, tmp)
		if e != nil {
			return fail(e)
		}
		result["colorCheck"] = tags
		for _, key := range []string{"color_range", "color_space", "color_transfer", "color_primaries", "pix_fmt"} {
			if obj(tags["source"])[key] != nil && obj(tags["different"])[key] != nil {
				return fail(fmt.Errorf("输出 %s 改变: %v", key, obj(tags["different"])[key]))
			}
		}
		if e = os.Link(tmp, dst); e != nil {
			return fail(e)
		}
	}
	return emit(result, 0)
}

func raftCheck() (bool, string) {
	p := repairPython()
	weights := filepath.Join(root(), "repair", "raft-small.pth")
	hint := "需要校验通过的 RAFT-Small 和 torchvision，详见 docs/repair.md。也可用 --flow classic"
	if !filepath.IsAbs(p) || !regular(p) || !regular(weights) {
		return false, hint
	}
	test := "import sys,hashlib;from torchvision.models.optical_flow import raft_small;sys.exit(hashlib.sha256(open(sys.argv[1],'rb').read()).hexdigest()!=sys.argv[2])"
	return exec.Command(p, "-I", "-B", "-c", test, weights, "01064c6dba73b0fc9fc8edf772248560a00a3acfd62ac6677e9eeebad9680e27").Run() == nil, hint
}

func sttnCheck(name string) (bool, string) {
	hint := "请安装已校验的 " + name + " 权重及 PyTorch，见 docs/repair.md"
	if !filepath.IsAbs(repairPython()) || !regular(filepath.Join(root(), "repair", name+".pth")) {
		return false, hint
	}
	check := sttnWorker + "\nimport torch,sys\nsys.exit(status(sys.argv[1],sys.argv[2]) != 'ready')"
	cmd := exec.Command(repairPython(), "-I", "-B", "-", filepath.Join(root(), "repair"), name)
	cmd.Stdin = strings.NewReader(check)
	return cmd.Run() == nil, hint
}
