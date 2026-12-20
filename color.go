package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

type colorOptions struct {
	vision, rotate, styleName                       string
	op, input, ref, interval, grade, output, preset string
	samples, variants, strength, stage              int
	run, mute, static, noStyle                      bool
}

func parseColor(args []string) (colorOptions, error) {
	var o colorOptions
	if len(args) < 2 || !contains("analyze match preview apply lut", args[0]) {
		return o, fmt.Errorf("见 vcut help color")
	}
	o.op, o.input = args[0], args[1]
	fs := flag.NewFlagSet("color "+o.op, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	if o.op != "lut" {
		fs.IntVar(&o.samples, "samples", 13, "")
	}
	if o.op != "analyze" {
		fs.StringVar(&o.output, "output", "", "")
		fs.BoolVar(&o.run, "run", false, "")
		fs.IntVar(&o.strength, "strength", -1, "")
	}
	if o.op == "preview" {
		fs.IntVar(&o.variants, "variants", 4, "")
	}
	if o.op == "apply" {
		fs.BoolVar(&o.mute, "mute", false, "")
	}
	if contains("match preview apply", o.op) {
		fs.StringVar(&o.vision, "vision", "", "")
		fs.StringVar(&o.rotate, "ref-rotate", "", "")
		fs.IntVar(&o.stage, "stage", 0, "")
		fs.BoolVar(&o.static, "static", false, "")
		fs.StringVar(&o.ref, "reference", "", "")
		fs.StringVar(&o.interval, "ref-range", "", "")
		if o.op != "match" {
			fs.StringVar(&o.styleName, "style", "", "")
			fs.BoolVar(&o.noStyle, "no-style", false, "")
			fs.StringVar(&o.grade, "grade", "", "")
			fs.StringVar(&o.preset, "preset", "", "")
		}
	}
	if e := fs.Parse(args[2:]); e != nil {
		return o, e
	}
	if fs.NArg() != 0 {
		return o, fmt.Errorf("多余参数，见 vcut help color")
	}
	var invalid string
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "stage" && (o.stage < 1 || o.stage > 2 || o.static || o.ref == "") {
			invalid = "stage"
		}
		if f.Value.String() == "" || f.Name == "strength" && o.strength < 0 {
			invalid = f.Name
		}
	})
	if o.vision != "" && (o.static || o.ref == "" || (o.vision != "full" && o.vision != "semantic")) {
		return o, fmt.Errorf("--vision 仅支持 --reference 动态调色时的 semantic 或 full")
	}
	if o.rotate != "" && (o.vision == "" || (o.rotate != "ccw" && o.rotate != "cw")) {
		return o, fmt.Errorf("--ref-rotate 需要 --vision，方向为 ccw 或 cw")
	}
	if invalid == "stage" {
		return o, fmt.Errorf("--stage 仅支持 --reference 动态调色时的 1 或 2")
	}
	if invalid != "" || o.strength > 100 || o.op != "lut" && (o.samples < 1 || o.samples > 32) || o.op == "preview" && (o.variants < 2 || o.variants > 6) {
		return o, fmt.Errorf("请检查参数，samples 1–32，strength 0–100，variants 2–6")
	}
	if contains("match preview apply", o.op) {
		count := 0
		for _, s := range []string{o.ref, o.grade, o.preset} {
			if s != "" {
				count++
			}
		}
		if o.static && o.ref == "" {
			return o, fmt.Errorf("--static 只用于 --reference")
		}
		if o.styleName != "" && !validStyleName(o.styleName) {
			return o, fmt.Errorf("无效风格名")
		}
		if o.noStyle && (count > 0 || o.styleName != "") {
			return o, fmt.Errorf("--no-style 不与参考片、风格、参数或预设同时使用")
		}
		if o.op == "match" && o.ref == "" {
			return o, fmt.Errorf("match 需要 --reference")
		}
		if o.ref == "" && o.interval != "" {
			return o, fmt.Errorf("--ref-range 仅用于参考片")
		}
		if count > 1 || (o.styleName != "" && (o.grade != "" || o.preset != "")) {
			return o, fmt.Errorf("调色来源冲突，请检查 --reference、--grade、--preset、--style")
		}
	}
	if o.op != "analyze" {
		ext := map[string]string{"match": ".json", "lut": ".cube", "apply": ".mp4", "preview": ".html"}[o.op]
		if o.output == "" && (o.run || o.op != "match") {
			return o, fmt.Errorf("需要 --output，文件后缀为 %s", ext)
		}
		if o.output != "" {
			abs, e := filepath.Abs(o.output)
			if e != nil || !strings.EqualFold(filepath.Ext(abs), ext) {
				return o, fmt.Errorf("输出后缀应为 %s", ext)
			}
			if _, e = os.Lstat(abs); !os.IsNotExist(e) {
				return o, fmt.Errorf("输出已存在或不可访问，未覆盖")
			}
			if d, e := os.Stat(filepath.Dir(abs)); e != nil || !d.IsDir() {
				return o, fmt.Errorf("输出目录不存在")
			}
			o.output = abs
		}
	}
	return o, nil
}

func readGrade(path string) (colorGrade, error) {
	g, a, e := readRecipe(path)
	if a != nil && e == nil {
		return g, fmt.Errorf("动态参数不能导出单张 LUT，需用 color match --static 生成固定参数")
	}
	return g, e
}

var jsonNull = regexp.MustCompile(`[:,\[]\s*null\s*[,}\]]`)

func containsNullJSON(data []byte) bool { return jsonNull.Match(data) }

func readRecipe(path string) (colorGrade, *adaptiveRecipe, error) {
	var g colorGrade
	info, e := os.Stat(path)
	if e != nil || !info.Mode().IsRegular() || info.Size() > 2<<20 {
		return g, nil, fmt.Errorf("需要 2 MiB 以内的本地调色 JSON")
	}
	data, e := os.ReadFile(path)
	if e != nil {
		return g, nil, e
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var fields map[string]json.RawMessage
	if json.Unmarshal(data, &fields) == nil && (string(fields["version"]) == "2" || string(fields["version"]) == "3" || string(fields["version"]) == "4") {
		var recipe adaptiveRecipe
		if dec.Decode(&recipe) != nil || len(fields) != recipe.Version+1 || fields["strength"] == nil || containsNullJSON(data) {
			return g, nil, fmt.Errorf("动态调色文件格式错误")
		}
		if recipe.Version >= 3 {
			var keys map[string]json.RawMessage
			if json.Unmarshal(fields["style"], &keys) != nil || len(keys) != 7 {
				return g, nil, fmt.Errorf("缺少风格参数")
			}
			var hues []float64
			if json.Unmarshal(keys["hues"], &hues) != nil || len(hues) != 8 {
				return g, nil, fmt.Errorf("需要八个色相分区")
			}
		}
		var rows []map[string]json.RawMessage
		if json.Unmarshal(fields["reference"], &rows) != nil {
			return g, nil, fmt.Errorf("缺少参考取样")
		}
		for _, row := range rows {
			var casts []map[string]float64
			if len(row) != 7 || json.Unmarshal(row["casts"], &casts) != nil || len(casts) != 3 {
				return g, nil, fmt.Errorf("参考色彩统计不完整")
			}
			for _, pair := range casts {
				if len(pair) != 2 {
					return g, nil, fmt.Errorf("参考偏色参数不完整")
				}
			}
		}
		g = neutralGrade()
		g.Strength = recipe.Strength
		return g, &recipe, recipe.validate()
	}
	if dec.Decode(&g) != nil || dec.Decode(new(any)) != io.EOF || json.Unmarshal(data, &fields) != nil || len(fields) != 9 || containsNullJSON(data) {
		return g, nil, fmt.Errorf("调色文件格式错误，请使用 color match 生成的完整 JSON")
	}
	for _, k := range []string{"shadows", "midtones", "highlights"} {
		var c map[string]float64
		if json.Unmarshal(fields[k], &c) != nil || len(c) != 2 {
			return g, nil, fmt.Errorf("缺少 %s 颜色参数", k)
		}
	}
	return g, nil, g.validate()
}

func presetGrade(name string) (colorGrade, error) {
	g := neutralGrade()
	switch name {
	case "anime-clear":
		g.Exposure = .12
		g.Contrast = 1.1
		g.Saturation = 1.10
		g.Shadows = colorCast{-.018, .035}
	case "cool":
		g.Shadows = colorCast{-.065, .09}
		g.Midtones = colorCast{-.035, .06}
		g.Highlights = colorCast{-.01, .025}
	case "warm":
		g.Shadows = colorCast{.01, -.015}
		g.Midtones = colorCast{.055, -.05}
		g.Highlights = colorCast{.035, -.025}
	default:
		return g, fmt.Errorf("预设仅支持 anime-clear、cool、warm")
	}
	return g, nil
}

func colorCommand(args []string) int {
	if len(args) == 0 || args[len(args)-1] == "--help" {
		return help([]string{"color"})
	}
	if args[0] == "style" {
		result, err := colorStyles().command(args[1:])
		if err != nil {
			return problem(2, "E_COLOR_STYLE", err)
		}
		return emit(result, 0)
	}
	opts, e := parseColor(args)
	if e != nil {
		return problem(2, "E_USAGE", e)
	}
	if opts.op != "lut" {
		if c := require("media"); c != 0 {
			return c
		}
	}
	report, e := opts.execute()
	if missing, ok := e.(colorMissing); ok {
		return emit(M{"code": "E_DEP", "features": []string{"color"}, "missing": M(missing), "sent": false}, 9)
	}
	if e != nil {
		return problem(11, "E_COLOR", e)
	}
	return emit(report, 0)
}

type colorMissing M

func (m colorMissing) Error() string { return fmt.Sprintf("缺少调色依赖 %v", M(m)) }

// A stored style may be static, adaptive, or adaptive with finishing.
// Check its actual rendering path before starting target analysis.
func colorFilters(a *adaptiveRecipe, strength int) []string {
	if a == nil {
		return []string{"libx264", "lut3d"}
	}
	filters := []string{"libx264", "haldclut"}
	if strength > 0 && a.Style != nil && a.Style.Stage == 2 {
		filters = append(filters, "unsharp", "lutyuv")
		if a.Style.Glow > 0 {
			filters = append(filters, "lutrgb", "gblur", "blend")
		}
		if a.Style.Grain > 0 {
			filters = append(filters, "noise")
		}
		if a.Style.Vignette > 0 {
			filters = append(filters, "vignette")
		}
	}
	return filters
}

func (o colorOptions) execute() (M, error) {
	start := time.Now()
	report := M{"operation": "color " + o.op, "state": "dry_run", "sent": false}
	if o.output != "" {
		report["output"] = o.output
	}
	var src colorSource
	var frames, refs []colorFrame
	var before, reference colorStats
	var grade colorGrade
	var recipe *adaptiveRecipe
	var plan *adaptivePlan
	var err error
	if o.op == "lut" {
		grade, err = readGrade(o.input)
	} else {
		src, err = openColorSource(o.input, "", o.op == "analyze")
		if err != nil {
			return nil, err
		}
		if o.op == "apply" && (src.info.Width%2 != 0 || src.info.Height%2 != 0) {
			return nil, fmt.Errorf("输出 H.264 需要偶数宽高")
		}
		size := 512
		frames, err = src.sample(o.samples, size)
		if err != nil {
			return nil, err
		}
		var used int
		before, used = summarizeColor(frames)
		report["input"], report["before"], report["samples"], report["usable"] = src.info, before, len(frames), used
		if o.op == "analyze" {
			rows := make([]M, 0, len(frames))
			for _, frame := range frames {
				rows = append(rows, M{"sampleSeconds": frame.t, "stats": frame.stats()})
			}
			report["frames"] = rows
			report["state"] = "analyzed"
			return report, nil
		}
		if o.op == "apply" {
			report["copyAudio"] = src.info.Audio && !o.mute
		}
		switch {
		case o.grade != "":
			report["styleSource"] = "grade"
			grade, recipe, err = readRecipe(o.grade)
		case o.preset != "":
			report["styleSource"] = "preset"
			grade, err = presetGrade(o.preset)
		case o.ref == "":
			grade, recipe, err = colorStyles().resolve(o.styleName, o.noStyle, report)
		default:
			report["styleSource"] = "reference"
			if o.styleName != "" {
				report["ignoredStyle"] = o.styleName
			}
			if used == 0 && o.static {
				return nil, fmt.Errorf("目标取样均接近纯黑或纯白，无法匹配")
			}
			ref, e := openColorSource(o.ref, o.interval, true)
			if e != nil {
				return nil, e
			}
			if o.static || o.op == "preview" {
				refs, e = ref.sample(o.samples, size)
				if e != nil {
					return nil, e
				}
			}
			if o.static {
				reference, used = summarizeColor(refs)
				if used == 0 {
					return nil, fmt.Errorf("参考取样均接近纯黑或纯白，请调整 --ref-range")
				}
				grade = matchColor(before, reference)
				report["reference"] = M{"media": ref.info, "stats": reference, "samples": len(refs), "usable": used, "start": ref.start, "end": ref.end}
			} else {
				grade = neutralGrade()
				var summary M
				recipe, summary, e = ref.buildReference(o)
				if e != nil {
					return nil, e
				}
				report["reference"] = summary
			}
		}
	}
	if err != nil {
		return nil, err
	}
	if o.strength >= 0 {
		grade.Strength = o.strength
	}
	if err = grade.validate(); err != nil {
		return nil, err
	}
	if o.op == "apply" {
		missing := colorMissing{}
		for _, filter := range colorFilters(recipe, grade.Strength) {
			if ok, hint := requirement(filter); !ok {
				missing[filter] = hint
			}
		}
		if len(missing) > 0 {
			return nil, missing
		}
	}
	var saved any = grade
	if recipe != nil {
		recipe.Strength = grade.Strength
		if err = recipe.validate(); err != nil {
			return nil, err
		}
		plan, err = src.analyzeMotion(*recipe)
		if err != nil {
			return nil, err
		}
		saved = *recipe
		report["adaptive"] = plan.summary()
	}
	report["grade"] = saved
	if o.op == "preview" {
		report["variants"] = o.variants
	}
	if o.run {
		var data []byte
		switch o.op {
		case "match":
			data, err = json.MarshalIndent(saved, "", "  ")
		case "lut":
			var b bytes.Buffer
			err = grade.cube(&b)
			data = b.Bytes()
		case "preview":
			if plan != nil {
				frames, err = src.adaptiveSamples(plan, o.samples)
				if err != nil {
					return nil, err
				}
			}
			data, err = colorPreviewNamed(frames, refs, grade, o.variants, plan, str(report["styleName"]))
		case "apply":
			report["result"], err = src.render(o.output, grade, o.mute, o.samples, plan)
			if err == nil {
				after := obj(report["result"])["stats"].(colorStats)
				warnings := []string{}
				if after.Black-before.Black > .03 {
					warnings = append(warnings, "近黑像素增加超过 3 个百分点，请检查阴影细节")
				}
				if after.White-before.White > .03 {
					warnings = append(warnings, "近白像素增加超过 3 个百分点，请检查高光细节")
				}
				report["warnings"] = warnings
			}
		}
		if err != nil {
			return nil, err
		}
		if o.op != "apply" {
			if err = writeColorFile(o.output, data); err != nil {
				return nil, err
			}
		}
		report["state"] = "saved"
	}
	report["elapsedSeconds"] = time.Since(start).Seconds()
	return report, nil
}
