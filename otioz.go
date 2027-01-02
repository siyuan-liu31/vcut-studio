package main

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
)

const otiozHelp = `vcut otioz pack timeline.json output.otioz [--run]
本地打包剪映外部草稿。默认只预检，--run 独占创建。无需登录或安装剪映。依赖 ffprobe。
清单示例 {"name":"Demo","fps":30,"tracks":[{"kind":"Video","clips":[{"file":"a.mp4","in":0,"frames":90}]}]}
Video / Audio 各轨独立排列。in 是素材入点，frames 是长度，gap 是片前空隙，均按项目帧计。
文件相对清单定位，整份源文件会随包交付。剪映首页 … → 导入外部剪映草稿。详见 docs/otioz.md。`

type otioSource struct {
	path, entry string
	stat        os.FileInfo
	info        M
}
type otioBundle struct {
	doc     M
	sources []otioSource
}

func otioTime(n int64, fps int) M {
	return M{"OTIO_SCHEMA": "RationalTime.1", "value": n, "rate": fps}
}
func otioRange(in, duration int64, fps int) M {
	return M{"OTIO_SCHEMA": "TimeRange.1", "start_time": otioTime(in, fps), "duration": otioTime(duration, fps)}
}
func otioItem(schema, name string) M {
	return M{"OTIO_SCHEMA": schema, "name": name, "metadata": M{}, "enabled": true, "source_range": nil, "effects": []M{}, "markers": []M{}}
}
func planOTIO(s *timelineSpec, inspect func(string) (M, error)) (*otioBundle, error) {
	bundle := &otioBundle{}
	seen := map[string]int{}
	stack := otioItem("Stack.1", "tracks")
	var tracks []M
	for i, tr := range s.Tracks {
		track := otioItem("Track.1", first(tr.Name, fmt.Sprintf("%s %d", tr.Kind, i+1)))
		track["kind"] = tr.Kind
		var items []M
		for _, clip := range tr.Clips {
			path := clip.File
			if path == "" {
				return nil, fmt.Errorf("轨道 %d 缺少本地 file", i+1)
			}
			idx, ok := seen[path]
			if !ok {
				st, err := os.Stat(path)
				if err != nil || !st.Mode().IsRegular() || st.Size() == 0 {
					return nil, fmt.Errorf("缺少本地媒体 %s", path)
				}
				ext := strings.ToLower(filepath.Ext(path))
				if !contains(".mp4 .mov .m4v .mkv .webm .avi .wav .mp3 .m4a .aac .flac .ogg", ext) || strings.ContainsAny(ext, " \t\n") {
					return nil, fmt.Errorf("不支持的媒体后缀 %q", ext)
				}
				info, err := inspect(path)
				if err != nil {
					return nil, fmt.Errorf("%s: %w", path, err)
				}
				idx = len(bundle.sources)
				seen[path] = idx
				bundle.sources = append(bundle.sources, otioSource{path, fmt.Sprintf("media/clip%04d%s", idx+1, ext), st, info})
			}
			media := bundle.sources[idx]
			kind := strings.ToLower(tr.Kind)
			dur, err := seconds(first(media.info[kind+"Duration"], media.info["duration"]))
			if err != nil || dur <= 0 || dur*float64(s.FPS) > float64(1<<53-1) || media.info[kind] == nil {
				return nil, fmt.Errorf("%s 缺少有效 %s 流或时长", path, tr.Kind)
			}
			avail := int64(math.Floor(dur*float64(s.FPS) + 0.0005))
			if clip.In+clip.Frames > avail {
				return nil, fmt.Errorf("%s 片段结束帧超过可用 %d 帧", path, avail)
			}
			if clip.Gap > 0 {
				gap := otioItem("Gap.1", "")
				gap["source_range"] = otioRange(0, clip.Gap, s.FPS)
				items = append(items, gap)
			}
			ref := M{"OTIO_SCHEMA": "ExternalReference.1", "name": "", "metadata": M{}, "available_range": otioRange(0, avail, s.FPS), "target_url": media.entry, "available_image_bounds": nil}
			item := otioItem("Clip.2", filepath.Base(path))
			item["source_range"] = otioRange(clip.In, clip.Frames, s.FPS)
			item["media_references"] = M{"DEFAULT_MEDIA": ref}
			item["active_media_reference_key"] = "DEFAULT_MEDIA"
			items = append(items, item)
		}
		track["children"] = items
		tracks = append(tracks, track)
	}
	stack["children"] = tracks
	bundle.doc = M{"OTIO_SCHEMA": "Timeline.1", "name": s.Name, "metadata": M{}, "global_start_time": otioTime(0, s.FPS), "tracks": stack}
	return bundle, nil
}

func (s otioSource) add(z *zip.Writer) error {
	f, e := os.Open(s.path)
	if e != nil {
		return e
	}
	defer f.Close()
	st, e := f.Stat()
	if e != nil || !os.SameFile(st, s.stat) || st.Size() != s.stat.Size() || !st.ModTime().Equal(s.stat.ModTime()) {
		return fmt.Errorf("预检后素材已变化 %s", s.path)
	}
	w, e := z.CreateHeader(&zip.FileHeader{Name: s.entry, Method: zip.Store})
	if e != nil {
		return e
	}
	if _, e = io.CopyN(w, f, st.Size()); e != nil {
		return e
	}
	after, e := f.Stat()
	if e != nil || after.Size() != st.Size() || !after.ModTime().Equal(st.ModTime()) {
		return fmt.Errorf("打包时素材已变化 %s", s.path)
	}
	return nil
}
func (b *otioBundle) write(path string) error {
	tmp, e := os.CreateTemp(filepath.Dir(path), ".vcut-otio-*")
	if e != nil {
		return e
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	z := zip.NewWriter(tmp)
	w, e := z.Create("version.txt")
	if e != nil {
		return e
	}
	if _, e = io.WriteString(w, "1.0.0"); e != nil {
		return e
	}
	w, e = z.Create("content.otio")
	if e != nil {
		return e
	}
	if e = json.NewEncoder(w).Encode(b.doc); e != nil {
		return e
	}
	for _, source := range b.sources {
		if e = source.add(z); e != nil {
			return e
		}
	}
	if e = z.Close(); e != nil {
		return e
	}
	if e = tmp.Close(); e != nil {
		return e
	}
	return os.Link(tmp.Name(), path)
}

func otiozCommand(a []string) int {
	if len(a) == 0 || a[0] == "help" || a[len(a)-1] == "--help" {
		return help([]string{"otioz"})
	}
	run := len(a) == 4 && a[3] == "--run"
	if (len(a) != 3 && !run) || a[0] != "pack" || !strings.EqualFold(filepath.Ext(a[2]), ".otioz") {
		return problem(2, "E_USAGE", errors.New("参见 vcut help otioz"))
	}
	a[0] = "export"
	return timelineCommand(a)
}
