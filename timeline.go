package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const timelineHelp = `vcut timeline export timeline.json 输出名[.otioz|.stdraft.json|.mp4] [--run]
默认离线预检，--run 仅创建新文件。无后缀按 vcut editor 选择。不会登录、上传、改已有工程或自动切换。
清单见 vcut help otioz。CapCut 需 width、height 和每片 source (vid://真实ID)，可省略 file。
MP4 是本地预览，支持一条视频轨、独立音轨及空隙。剪映草稿包含完整素材。`

type timelineSpec struct {
	frames int64
	clips  int
	Name   string `json:"name"`
	FPS    int    `json:"fps"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
	Tracks []struct {
		Name  string `json:"name"`
		Kind  string `json:"kind"`
		Clips []struct {
			Source string `json:"source"`
			File   string `json:"file"`
			In     int64  `json:"in"`
			Frames int64  `json:"frames"`
			Gap    int64  `json:"gap"`
		} `json:"clips"`
	} `json:"tracks"`
}

func readTimeline(file string) (*timelineSpec, error) {
	src, e := filepath.Abs(file)
	if e != nil {
		return nil, e
	}
	f, e := os.Open(src)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	dec := json.NewDecoder(f)
	dec.DisallowUnknownFields()
	var s timelineSpec
	if e = dec.Decode(&s); e != nil {
		return nil, e
	}
	if dec.Decode(new(any)) != io.EOF || strings.TrimSpace(s.Name) == "" || s.FPS < 1 || s.FPS > 240 || len(s.Tracks) == 0 {
		return nil, errors.New("需要单个含名称、整数帧率 1..240 和轨道的清单")
	}

	if s.Width < 0 || s.Height < 0 || (s.Width == 0) != (s.Height == 0) {
		return nil, errors.New("画幅需要成对的正整数 width 和 height")
	}
	const limit = int64(1 << 43)
	for i, tr := range s.Tracks {
		if (tr.Kind != "Video" && tr.Kind != "Audio") || len(tr.Clips) == 0 {
			return nil, fmt.Errorf("轨道 %d 需要 Video 或 Audio 和至少一个片段", i+1)
		}
		var cursor int64
		for j := range tr.Clips {
			c := &tr.Clips[j]
			if c.In < 0 || c.Gap < 0 || c.Frames <= 0 || c.Frames > limit-c.In || c.Gap > limit-cursor-c.Frames {
				return nil, fmt.Errorf("轨道 %d 片段 %d 帧范围无效", i+1, j+1)
			}
			if c.File != "" && !filepath.IsAbs(c.File) {
				c.File = filepath.Join(filepath.Dir(src), c.File)
			}
			cursor += c.Gap + c.Frames
			s.clips++
		}
		s.frames = max(s.frames, cursor)
	}
	return &s, nil
}

func (s *timelineSpec) ms(frame int64) int64 { return (frame*1000 + int64(s.FPS)/2) / int64(s.FPS) }

// Round absolute frame boundaries once, avoiding accumulated millisecond drift.
func (s *timelineSpec) stdraft() (M, error) {
	if s.Width < 1 || s.Height < 1 {
		return nil, errors.New("CapCut 需要 width 和 height")
	}
	segments := []M{{"id": "draft", "type": "DRAFT", "attributes": M{"width": s.Width, "height": s.Height, "ratio_type": "custom"}}}
	layers := map[string]int{}
	for i, tr := range s.Tracks {
		var cursor int64
		for j, c := range tr.Clips {
			id, ok := strings.CutPrefix(c.Source, "vid://")
			if !ok || id == "" || strings.ContainsAny(id, "/\\ \n\t\r?#") || strings.HasPrefix(id, "REPLACE_WITH_") {
				return nil, fmt.Errorf("轨道 %d 片段 %d 缺少有效的 vid:// 素材引用，未上传", i+1, j+1)
			}
			cursor += c.Gap
			kind, meta := "VIDEO", "video"
			if tr.Kind == "Audio" {
				kind, meta = "AUDIO", "SOUND"
			}
			segments = append(segments, M{"id": fmt.Sprintf("t%d-c%d", i+1, j+1), "type": kind, "parent_id": "draft",
				"attributes": M{"source": c.Source, "meta_type": meta, "start.ms": s.ms(c.In), "volume": 1},
				"layout":     M{"layer": layers[kind]},
				"timeline":   M{"start.ms": s.ms(cursor), "duration.ms": s.ms(cursor+c.Frames) - s.ms(cursor)}})
			cursor += c.Frames
		}
		layers[strings.ToUpper(tr.Kind)]++
	}
	return M{"version": "0.1.0", "segments": segments}, nil
}

func timelineCommand(a []string) int {
	if len(a) == 0 || a[0] == "help" || a[len(a)-1] == "--help" {
		return help([]string{"timeline"})
	}
	run := len(a) == 4 && a[3] == "--run"
	if (len(a) != 3 && !run) || a[0] != "export" {
		return problem(2, "E_USAGE", errors.New("参见 vcut help timeline"))
	}
	kind, target, e := timelineTarget(a[2])
	if e != nil {
		return problem(2, "E_EDITOR", e)
	}
	dest, e := filepath.Abs(target)
	if e != nil {
		return problem(2, "E_USAGE", e)
	}
	if _, e = os.Lstat(dest); !os.IsNotExist(e) {
		return problem(2, "E_EXISTS", errors.New("目标已存在或不可访问，未覆盖"))
	}
	if st, err := os.Stat(filepath.Dir(dest)); err != nil || !st.IsDir() {
		return problem(2, "E_USAGE", errors.New("需要已有输出目录"))
	}
	s, e := readTimeline(a[1])
	if e != nil {
		return problem(2, "E_TIMELINE", e)
	}
	out := M{"state": "dry_run", "editor": kind, "output": dest, "sent": false, "name": s.Name, "fps": s.FPS, "frames": s.frames, "seconds": float64(s.frames) / float64(s.FPS), "tracks": len(s.Tracks), "clips": s.clips}
	var write func(string) error
	if kind == "capcut" {
		doc, err := s.stdraft()
		if err != nil {
			return problem(2, "E_STDRAFT", err)
		}
		write = func(path string) error { return writeNewJSON(path, doc) }
	} else {
		dep := "otioz"
		if kind == "local" {
			dep = "media"
		}
		if c := require(dep); c != 0 {
			return c
		}
		b, err := planOTIO(s, func(path string) (M, error) { return probeDetails(path, true) })
		if err != nil {
			return problem(2, "E_TIMELINE", err)
		}
		out["files"] = len(b.sources)
		write = b.write
		if kind == "jianying" && s.Width > 0 {
			out["notice"] = "OTIOZ 不写入画布尺寸，导入后请核对画幅"
		}
		if kind == "local" {
			write, err = s.localRender(b)
			if err != nil {
				return problem(2, "E_TIMELINE", err)
			}
		}
	}
	if run {
		if e = write(dest); e != nil {
			return problem(11, "E_TIMELINE", e)
		}
		out["state"] = "created"
	}
	return emit(out, 0)
}
