package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

func topazDir() string {
	return first(os.Getenv("VCUT_TOPAZ_DIR"), "/Applications/Topaz Video AI.app/Contents")
}
func topazModels() string { return filepath.Join(topazDir(), "Resources", "models") }
func topazBin() string    { return filepath.Join(topazDir(), "MacOS", "ffmpeg") }

type upscalePlan struct {
	Width, Height int
	Model         string
	Adjust        map[string]float64
}

func topazPlan(p string, i clipStats) (*upscalePlan, error) {
	if p == "" {
		return nil, fmt.Errorf("请用 --topaz-preset 指定预设名或 JSON 路径")
	}
	if !strings.HasSuffix(strings.ToLower(p), ".json") && p == filepath.Base(p) {
		p = filepath.Join(topazDir(), "Resources", "presets", p+".json")
	}
	b, e := os.ReadFile(p)
	if e != nil {
		return nil, e
	}
	var preset M
	if e = json.Unmarshal(b, &preset); e != nil {
		return nil, e
	}
	settings := obj(preset["settings"])
	for k, v := range settings {
		if k != "output" && k != "enhance" && obj(v)["active"] == true {
			return nil, fmt.Errorf("不支持附加滤镜 %s", k)
		}
	}
	a, o, enc := obj(settings["enhance"]), obj(settings["output"]), obj(preset["outputSettings"])
	if a["active"] != true || a["model"] != "prob-4" || a["auto"] != 1.0 || a["videoType"] != 1.0 || a["focusFixLevel"] != "Off" || a["addNoise"] != 0.0 || a["isSecondEnhancement"] == true {
		return nil, fmt.Errorf("需要单次 Proteus v4 逐行预设 (auto=1)，关闭噪点和焦点修复")
	}
	if i.Width*9 != i.Height*16 || i.Width > 3840 || o["active"] != true || o["outSizeMethod"] != 7.0 || o["cropToFit"] != false || o["lockAspectRatio"] != true || o["outputPAR"] != 0.0 {
		return nil, fmt.Errorf("仅支持 16:9 横屏输入，预设需锁定比例、无裁剪、4K UHD")
	}
	if enc["active"] != true || enc["encoderId"] != "h264-high-osx-dynamic" || enc["dynamicCompressionLevel"] != "High" || enc["extension"] != "mp4" || str(enc["lutFilepath"]) != "" {
		return nil, fmt.Errorf("需使用 macOS H.264 High 动态高质量 MP4，无 LUT")
	}
	plan := &upscalePlan{3840, 2160, "prob-4", map[string]float64{}}
	for k, field := range map[string]string{"preblur": "deblur", "noise": "denoise", "details": "detail", "halo": "dehalo", "blur": "sharpen", "compression": "compress", "blend": "recoverOriginalDetailValue"} {
		v, ok := a[field].(float64)
		if !ok || v < -100 || v > 100 || k == "blend" && v < 0 {
			return nil, fmt.Errorf("预设参数无效 %s", field)
		}
		plan.Adjust[k] = v / 100
	}
	return plan, nil
}
func (p *upscalePlan) filter() string {
	f := fmt.Sprintf("tvai_up=model=%s:scale=0:w=%d:h=%d", p.Model, p.Width, p.Height)
	for _, k := range strings.Fields("preblur noise details halo blur compression blend") {
		f += ":" + k + "=" + strconv.FormatFloat(p.Adjust[k], 'f', -1, 64)
	}
	return f + fmt.Sprintf(":estimate=8:device=-2:vram=1:instances=1:download=0,scale=w=%d:h=%d:flags=lanczos:threads=0", p.Width, p.Height)
}
func (p *upscalePlan) render(input, work string) (string, error) {
	out := filepath.Join(work, "upscaled.mp4")
	cmd := exec.Command(topazBin(), "-hide_banner", "-nostdin", "-n", "-protocol_whitelist", "file", "-i", input, "-map", "0:v:0", "-an", "-sn", "-dn", "-sws_flags", "spline+accurate_rnd+full_chroma_int", "-vf", p.filter(), "-c:v", "h264_videotoolbox", "-profile:v", "high", "-pix_fmt", "yuv420p", "-allow_sw", "1", "-g", "30", "-b:v", "0", "-q:v", "82", "-map_metadata", "-1", "-movflags", "+faststart", out)
	cmd.Dir = work
	cmd.Env = append(os.Environ(), "TVAI_MODEL_DIR="+topazModels(), "TVAI_MODEL_DATA_DIR="+topazModels())
	return out, engineProcess(cmd, filepath.Join(work, "topaz.log"))
}
