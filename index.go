package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Only index metadata and fingerprints. Keep user labels across refreshes.
type localClip struct {
	ID         string  `json:"id"`
	Rel        string  `json:"relative"`
	Size       int64   `json:"size"`
	Modified   int64   `json:"modified"`
	Seconds    float64 `json:"seconds,omitempty"`
	Resolution string  `json:"resolution,omitempty"`
	FPS        float64 `json:"fps,omitempty"`
	Signature  []byte  `json:"signature,omitempty"`
}
type localLibrary struct {
	Version    int                 `json:"version"`
	Root       string              `json:"root"`
	Profile    string              `json:"profile"`
	Vocabulary map[string][]string `json:"vocabulary,omitempty"`
	Probe      bool                `json:"probe"`
	Visual     bool                `json:"visual"`
	Clips      []localClip         `json:"clips"`
	Tags       map[string][]string `json:"tags,omitempty"`
}

const videoExts = ".mp4 .mov .m4v .mkv .webm .avi .mpg .mpeg .mts .m2ts .ts .flv .wmv .mxf .3gp"

var indexName = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)

func indexFile(name string) (string, error) {
	if !indexName.MatchString(name) {
		return "", fmt.Errorf("库名用 1–64 位小写字母、数字、下划线或短横线，首位为字母或数字")
	}
	base := os.Getenv("VCUT_INDEX_DIR")
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		base = filepath.Join(home, ".local", "share", "vcut", "indexes")
	}
	if !filepath.IsAbs(base) {
		return "", fmt.Errorf("VCUT_INDEX_DIR 需要绝对路径")
	}
	return filepath.Join(base, "library-"+name+".json"), nil
}

func clipID(rel string) string { return fmt.Sprintf("v%x", sha256.Sum256([]byte(rel)))[:21] }
func loadLibrary(file string) (localLibrary, error) {
	var db localLibrary
	if st, err := os.Lstat(file); err != nil {
		return db, err
	} else if !st.Mode().IsRegular() {
		return db, fmt.Errorf("索引路径必须是普通文件")
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return db, err
	}
	if err = json.Unmarshal(data, &db); err != nil || db.Version != 1 || !filepath.IsAbs(db.Root) {
		return db, fmt.Errorf("索引格式无效或版本不兼容，已保留原文件")
	}
	for _, c := range db.Clips {
		if !fs.ValidPath(c.Rel) || !filepath.IsLocal(c.Rel) || clipID(c.Rel) != c.ID || len(c.Signature) != 0 && len(c.Signature) != signatureSize {
			return db, fmt.Errorf("索引记录无效，已保留原文件")
		}
	}
	return db, nil
}

func editLibrary(file string, change func(*localLibrary) (M, error)) (M, error) {
	dir := filepath.Dir(file)
	if e := os.MkdirAll(dir, 0700); e != nil {
		return nil, e
	}
	lock := file + ".lock"
	if e := os.Mkdir(lock, 0700); e != nil {
		return nil, fmt.Errorf("索引写锁不可用，请核对其他进程 %w", e)
	}
	defer os.Remove(lock)
	db, e := loadLibrary(file)
	if e != nil && !errors.Is(e, fs.ErrNotExist) {
		return nil, e
	}
	result, e := change(&db)
	if e != nil {
		return nil, e
	}
	f, e := os.CreateTemp(dir, ".index-")
	if e != nil {
		return nil, e
	}
	defer os.Remove(f.Name())
	e = json.NewEncoder(f).Encode(db)
	if e == nil {
		e = f.Sync()
	}
	closeErr := f.Close()
	if e == nil {
		e = closeErr
	}
	if e == nil {
		e = os.Rename(f.Name(), file)
	}
	return result, e
}

func vocabulary(name string) (map[string][]string, error) {
	switch name {
	case "general":
		return nil, nil
	case "anime":
		return map[string][]string{"奔跑": {"跑步", "疾跑", "冲刺"}, "回头": {"回眸", "转头", "扭头"}, "战斗": {"打斗", "交锋", "对决"}}, nil
	case "film":
		return map[string][]string{"特写": {"closeup", "close-up"}, "远景": {"wide shot"}, "空镜": {"establishing"}}, nil
	case "vlog":
		return map[string][]string{"旅行": {"travel", "旅拍"}, "日落": {"sunset", "夕阳"}, "海边": {"海岸", "beach"}}, nil
	case "product":
		return map[string][]string{"产品": {"product"}, "开箱": {"unboxing"}, "细节": {"detail", "macro"}}, nil
	}
	if !strings.HasPrefix(name, "@") {
		return nil, fmt.Errorf("未知 profile，见 vcut help index")
	}
	b, e := os.ReadFile(name[1:])
	if e != nil {
		return nil, e
	}
	var v map[string][]string
	if json.Unmarshal(b, &v) != nil || len(v) == 0 {
		return nil, fmt.Errorf("词库应为非空 JSON 对象，值为同义词数组")
	}
	for label, words := range v {
		for _, word := range append([]string{label}, words...) {
			if strings.TrimSpace(word) == "" {
				return nil, fmt.Errorf("词库不能含空词")
			}
		}
	}
	return v, nil
}

func (db *localLibrary) scan() (M, error) {
	old := map[string]localClip{}
	for _, c := range db.Clips {
		old[c.Rel] = c
	}
	var rows []localClip
	reused, added, changed, issues := 0, 0, 0, 0
	examples := []string{}
	e := filepath.WalkDir(db.Root, func(path string, d fs.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if path == db.Root {
			return nil
		}
		if strings.HasPrefix(d.Name(), ".") || d.Type()&os.ModeSymlink != 0 {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() || !contains(videoExts, strings.ToLower(filepath.Ext(path))) {
			return nil
		}
		st, e := d.Info()
		if e != nil {
			return e
		}
		if !st.Mode().IsRegular() {
			return nil
		}
		rel, e := filepath.Rel(db.Root, path)
		if e != nil {
			return e
		}
		rel = filepath.ToSlash(rel)
		c, exists := old[rel]
		delete(old, rel)
		fresh := exists && c.same(st)
		if !fresh {
			if exists {
				changed++
			} else {
				added++
			}
			c = localClip{ID: clipID(rel), Rel: rel, Size: st.Size(), Modified: st.ModTime().UnixNano()}
		}
		needsProbe := db.Probe && c.Seconds == 0
		needsVisual := db.Visual && len(c.Signature) == 0
		if fresh && !needsProbe && !needsVisual {
			reused++
		}
		if needsProbe {
			c.inspect(path)
		}
		if needsVisual && c.Seconds > 0 {
			c.Signature, _ = fingerprint(path, c.Seconds)
		}
		if db.Probe && c.Seconds == 0 || db.Visual && len(c.Signature) == 0 {
			issues++
			if len(examples) < 3 {
				examples = append(examples, rel)
			}
		}
		rows = append(rows, c)
		return nil
	})
	if e != nil {
		return nil, e
	}
	if len(rows) == 0 && len(db.Clips) > 0 {
		return nil, fmt.Errorf("目录意外为空，保留原有索引，请检查挂载位置")
	}
	db.Clips = rows
	out := M{"total": len(rows), "added": added, "changed": changed, "removed": len(old), "reused": reused, "profile": db.Profile, "probe": db.Probe, "visual": db.Visual, "incomplete": issues}
	if issues > 0 {
		out["examples"] = examples
	}
	return out, nil
}
func (c localClip) same(st fs.FileInfo) bool {
	return st != nil && st.Mode().IsRegular() && st.Size() == c.Size && st.ModTime().UnixNano() == c.Modified
}
func (c *localClip) inspect(path string) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	b, e := exec.CommandContext(ctx, "ffprobe", "-v", "error", "-protocol_whitelist", "file", "-select_streams", "V:0", "-show_entries", "format=duration:stream=duration,width,height,avg_frame_rate", "-of", "json", path).Output()
	var r M
	if e != nil || json.Unmarshal(b, &r) != nil {
		return
	}
	streams := asList(r["streams"])
	if len(streams) == 0 {
		return
	}
	v := obj(streams[0])
	c.Seconds, _ = seconds(first(v["duration"], obj(r["format"])["duration"]))
	c.Resolution = fmt.Sprintf("%vx%v", v["width"], v["height"])
	a, bottom, _ := strings.Cut(str(v["avg_frame_rate"]), "/")
	n, _ := strconv.ParseFloat(a, 64)
	d, _ := strconv.ParseFloat(bottom, 64)
	if d > 0 {
		c.FPS = n / d
	}
}

func listLocalIndexes() int {
	file, e := indexFile("default")
	if e != nil {
		return problem(13, "E_INDEX", e)
	}
	entries, e := os.ReadDir(filepath.Dir(file))
	if e != nil && !os.IsNotExist(e) {
		return problem(13, "E_INDEX", e)
	}
	names := []string{}
	for _, d := range entries {
		n := strings.TrimSuffix(strings.TrimPrefix(d.Name(), "library-"), ".json")
		if d.Type().IsRegular() && d.Name() == "library-"+n+".json" && indexName.MatchString(n) {
			names = append(names, n)
		}
	}
	return emit(M{"indexes": names}, 0)
}

func indexCommand(args []string) int {
	if len(args) == 1 && args[0] == "--list" {
		return listLocalIndexes()
	}
	if len(args) == 0 || contains("--help -h", args[0]) {
		return help([]string{"index"})
	}
	name, dir, profile := "default", "", ""
	var refresh, dry, probeMedia, visual bool
	for i := 0; i < len(args); i++ {
		s := args[i]
		switch s {
		case "--refresh":
			refresh = true
		case "--dry-run":
			dry = true
		case "--probe":
			probeMedia = true
		case "--visual":
			visual = true
		case "--name", "--profile":
			i++
			if i >= len(args) || strings.HasPrefix(args[i], "-") || args[i] == "" {
				return problem(2, "E_USAGE", fmt.Errorf("%s 缺少参数", s))
			}
			if s == "--name" {
				name = args[i]
			} else {
				profile = args[i]
			}
		default:
			if strings.HasPrefix(s, "-") || dir != "" || strings.TrimSpace(s) == "" {
				return problem(2, "E_USAGE", fmt.Errorf("请指定一个素材目录，见 vcut help index"))
			}
			dir = s
		}
	}
	file, e := indexFile(name)
	if e != nil {
		return problem(2, "E_USAGE", e)
	}
	if dir == "" && !refresh {
		return problem(2, "E_USAGE", fmt.Errorf("请指定素材目录或 --refresh"))
	}
	change := func(db *localLibrary) (M, error) {
		if db.Version == 0 && refresh {
			return nil, fmt.Errorf("指定的库尚未建立")
		}
		if db.Version != 0 && !refresh {
			return nil, fmt.Errorf("库名已使用，更新用 --refresh，新建用 --name")
		}
		src, e := filepath.Abs(first(dir, db.Root))
		if e != nil {
			return nil, e
		}
		src, e = filepath.EvalSymlinks(src)
		if e != nil {
			return nil, e
		}
		st, e := os.Stat(src)
		if e != nil || !st.IsDir() {
			return nil, fmt.Errorf("无法读取素材目录")
		}
		if db.Root != "" && db.Root != src {
			return nil, fmt.Errorf("素材根目录不匹配，已保留原库")
		}
		db.Root = src
		db.Version = 1
		if profile != "" || db.Profile == "" {
			db.Profile = first(profile, "general")
			db.Vocabulary, e = vocabulary(db.Profile)
			if e != nil {
				return nil, e
			}
			if strings.HasPrefix(db.Profile, "@") {
				db.Profile = "custom"
			}
		}
		db.Visual = db.Visual || visual
		db.Probe = db.Probe || probeMedia || db.Visual
		if db.Probe {
			if _, e = exec.LookPath("ffprobe"); e != nil {
				return nil, e
			}
		}
		if db.Visual {
			if _, e = exec.LookPath("ffmpeg"); e != nil {
				return nil, e
			}
		}
		return db.scan()
	}
	var out M
	if dry {
		var db localLibrary
		db, e = loadLibrary(file)
		if e == nil || errors.Is(e, fs.ErrNotExist) {
			out, e = change(&db)
		}
	} else {
		out, e = editLibrary(file, change)
	}
	if e != nil {
		if errors.Is(e, exec.ErrNotFound) {
			if strings.Contains(e.Error(), "ffprobe") {
				return require("probe")
			}
			return require("visual")
		}
		return problem(13, "E_INDEX", e)
	}
	out["index"] = name
	out["dryRun"] = dry
	return emit(out, 0)
}

func tagCommand(a []string) int {
	if len(a) == 0 || a[0] == "--help" {
		return help([]string{"tag"})
	}
	id := a[0]
	name := "default"
	if len(a) > 2 && a[1] == "--index" {
		name = a[2]
		a = append([]string{id}, a[3:]...)
	}
	if len(a) < 3 || !contains("--add --remove", a[1]) {
		return problem(2, "E_USAGE", fmt.Errorf("见 vcut help tag"))
	}
	file, e := indexFile(name)
	if e != nil {
		return problem(2, "E_USAGE", e)
	}
	out, e := editLibrary(file, func(db *localLibrary) (M, error) {
		for _, c := range db.Clips {
			if c.ID != id {
				continue
			}
			tags := map[string]bool{}
			for _, v := range db.Tags[id] {
				tags[v] = true
			}
			for _, v := range a[2:] {
				v = strings.TrimSpace(v)
				if v == "" || strings.HasPrefix(v, "--") {
					return nil, fmt.Errorf("无效标签")
				}
				tags[v] = a[1] == "--add"
			}
			list := []string{}
			for v, keep := range tags {
				if keep {
					list = append(list, v)
				}
			}
			sort.Strings(list)
			if db.Tags == nil {
				db.Tags = map[string][]string{}
			}
			db.Tags[id] = list
			return M{"index": name, "id": id, "tags": list}, nil
		}
		return nil, fmt.Errorf("通用库中未找到此编号")
	})
	if e != nil {
		return problem(13, "E_INDEX", e)
	}
	return emit(out, 0)
}
