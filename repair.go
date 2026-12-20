package main

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
)

//go:embed repair_lama.py
var repairLaMa string

//go:embed repair_ocr.swift
var repairVision string

func repairPython() string {
	if p := os.Getenv("VCUT_REPAIR_PYTHON"); p != "" {
		return p
	}
	if runtime.GOOS == "windows" {
		return filepath.Join(root(), "repair", ".venv", "Scripts", "python.exe")
	}
	return filepath.Join(root(), "repair", ".venv", "bin", "python")
}

func lamaCommand(a ...string) *exec.Cmd {
	return exec.Command(repairPython(), append([]string{"-I", "-B", "-c", repairLaMa, filepath.Join(root(), "repair", "big-lama.pt")}, a...)...)
}

func lamaCheck() (bool, string) {
	if !filepath.IsAbs(repairPython()) || !regular(repairPython()) || lamaCommand().Run() != nil {
		return false, "准备独立的 Python 环境与校验通过的 big-lama.pt，见 docs/repair.md"
	}
	return true, ""
}

func repair(a []string) int {
	if len(a) == 0 {
		return help([]string{"repair"})
	}
	switch a[0] {
	case "watermark", "subtitles", "both":
		return repairVideo(a)
	case "colors":
		if len(a) == 3 {
			if code := require("probe"); code != 0 {
				return code
			}
			result, err := compareTags(a[1], a[2])
			if err != nil {
				return problem(11, "E_MEDIA", err)
			}
			return emit(result, 0)
		}
	case "ocr":
		if len(a) >= 2 {
			return repairOCR(a[1], a[2:])
		}
	case "fill":
		if len(a) == 4 || len(a) == 5 && a[4] == "--run" {
			if code := require("lama"); code != 0 {
				return code
			}
			mode := "plan"
			if len(a) == 5 {
				mode = "run"
			}
			cmd := lamaCommand(a[1], a[2], a[3], mode)
			var msg bytes.Buffer
			cmd.Stderr = &msg
			b, e := cmd.Output()
			if e != nil {
				return problem(11, "E_MEDIA", fmt.Errorf("LaMa %w %s", e, msg.String()))
			}
			var result M
			if e = json.Unmarshal(b, &result); e != nil {
				return problem(11, "E_MEDIA", e)
			}
			return emit(result, 0)
		}
	}
	return problem(2, "E_USAGE", fmt.Errorf("参见 vcut help repair"))
}

var tagFields = []string{"pix_fmt", "color_space", "color_range", "color_primaries", "color_transfer", "chroma_location", "bits_per_raw_sample"}

func colorTags(path string) (M, error) {
	p, e := filepath.Abs(path)
	if e != nil || !regular(p) {
		return nil, fmt.Errorf("需要本地视频")
	}
	b, e := exec.Command("ffprobe", "-v", "error", "-protocol_whitelist", "file", "-select_streams", "V:0", "-show_entries", "stream="+strings.Join(tagFields, ","), "-of", "json", p).Output()
	if e != nil {
		return nil, e
	}
	var out struct{ Streams []M }
	if json.Unmarshal(b, &out) != nil || len(out.Streams) != 1 {
		return nil, fmt.Errorf("未读到视频流")
	}
	return out.Streams[0], nil
}

func compareTags(src, dst string) (M, error) {
	a, e := colorTags(src)
	if e != nil {
		return nil, e
	}
	b, e := colorTags(dst)
	if e != nil {
		return nil, e
	}
	diff := M{}
	unknown := []string{}
	for _, k := range tagFields {
		if a[k] != b[k] {
			diff[k] = []any{a[k], b[k]}
		}
		if a[k] == nil || b[k] == nil || a[k] == "unknown" || b[k] == "unknown" {
			unknown = append(unknown, k)
		}
	}
	return M{"source": a, "output": b, "different": diff, "unspecified": unknown, "sameTags": len(diff) == 0}, nil
}

var roiSpec = regexp.MustCompile(`^[0-9]+,[0-9]+,[1-9][0-9]*,[1-9][0-9]*$`)
var showPTS = regexp.MustCompile(`showinfo[^\n]*\bn:\s*\d+\s+pts:\s*(-?\d+)`)

func repairOCR(path string, a []string) int {
	flags := flag.NewFlagSet("ocr", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	rate := flags.String("fps", "3", "")
	start := flags.String("start", "0", "")
	end := flags.String("end", "", "")
	roi := flags.String("roi", "", "")
	fail := func(e error) int { return problem(11, "E_MEDIA", e) }
	usage := func() int {
		return problem(2, "E_USAGE", fmt.Errorf("检查输入、取样时间和区域，参见 vcut help repair"))
	}
	p, err := filepath.Abs(path)
	if flags.Parse(a) != nil || flags.NArg() != 0 || err != nil || !regular(p) {
		return usage()
	}
	fps, e := seconds(*rate)
	s, se := seconds(*start)
	if e != nil || se != nil || fps > 240 {
		return usage()
	}
	args := []string{"-hide_banner", "-nostdin", "-nostats", "-xerror", "-noautorotate", "-protocol_whitelist", "file", "-ss", strconv.FormatFloat(s, 'f', 6, 64), "-i", p}
	if *end != "" {
		stop, err := seconds(*end)
		if err != nil || stop <= s {
			return usage()
		}
		args = append(args, "-t", strconv.FormatFloat(stop-s, 'f', 6, 64))
	}
	if code := require("ocr"); code != 0 {
		return code
	}
	filters := ""
	if fps > 0 {
		filters = fmt.Sprintf("select='isnan(prev_selected_t)+gte(t*%g+0.000001,selected_n)',", fps)
	}
	if *roi != "" {
		if !roiSpec.MatchString(*roi) {
			return usage()
		}
		v := strings.Split(*roi, ",")
		r := [4]int{}
		for i, t := range v {
			n, err := strconv.ParseInt(t, 10, 32)
			if err != nil {
				return usage()
			}
			r[i] = int(n)
		}
		info, err := probe(p)
		if err != nil {
			return fail(err)
		}
		video := obj(info["video"])
		width, _ := video["width"].(float64)
		height, _ := video["height"].(float64)
		if float64(r[0])+float64(r[2]) > width || float64(r[1])+float64(r[3]) > height {
			return usage()
		}
		filters += fmt.Sprintf("crop=%d:%d:%d:%d:exact=1,", r[2], r[3], r[0], r[1])
	}
	args = append(args, "-map", "0:V:0", "-an", "-sn", "-vf", filters+"settb=AVTB,showinfo=checksum=0", "-fps_mode", "passthrough", "-c:v", "bmp", "-f", "image2pipe", "pipe:1")
	dir, err := os.MkdirTemp("", "vcut-vision-")
	if err != nil {
		return fail(err)
	}
	defer os.RemoveAll(dir)
	script := filepath.Join(dir, "scan.swift")
	if err = os.WriteFile(script, []byte(repairVision), 0600); err != nil {
		return fail(err)
	}
	ff := exec.Command("ffmpeg", args...)
	scan := exec.Command("swift", script)
	var log, warn, output bytes.Buffer
	ff.Stderr = &log
	scan.Stderr = &warn
	scan.Stdout = &output
	pipe, err := ff.StdoutPipe()
	if err != nil {
		return fail(err)
	}
	scan.Stdin = pipe
	if err = ff.Start(); err != nil {
		return fail(err)
	}
	err = scan.Run()
	pipe.Close()
	ffErr := ff.Wait()
	if err != nil {
		return fail(fmt.Errorf("Vision %w %s", err, warn.String()))
	}
	if ffErr != nil {
		return fail(fmt.Errorf("FFmpeg %w %s", ffErr, log.String()[max(0, log.Len()-500):]))
	}
	stamps := showPTS.FindAllSubmatch(log.Bytes(), -1)
	dec := json.NewDecoder(&output)
	hits := []M{}
	count := 0
	for dec.More() {
		var row []M
		if e := dec.Decode(&row); e != nil || count >= len(stamps) {
			return fail(fmt.Errorf("OCR 帧与时间戳不符"))
		}
		pts, _ := strconv.ParseFloat(string(stamps[count][1]), 64)
		if len(row) > 0 {
			hits = append(hits, M{"sample": count, "seconds": s + pts/1e6, "items": row})
		}
		count++
	}
	if count == 0 || (*end == "" && count != len(stamps)) {
		return fail(fmt.Errorf("没有有效取样或时间戳不全"))
	}
	return emit(M{"sampled": count, "roi": *roi, "fps": fps, "hits": hits}, 0)
}
