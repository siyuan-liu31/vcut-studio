package main

import (
	"context"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

const frameSize = 8 * 8 * 3
const signatureSize = 3 * frameSize

// Keep only the spatial colour averages of three frames. No audio is read.
func fingerprint(path string, duration float64) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	var signature []byte
	for _, frac := range []float64{.15, .5, .85} {
		args := []string{"-nostdin", "-v", "error", "-protocol_whitelist", "file", "-threads", "1"}
		if duration > 0 {
			args = append(args, "-ss", fmt.Sprintf("%.6f", duration*frac))
		}
		args = append(args, "-i", path, "-map", "0:V:0", "-an", "-sn", "-dn", "-vf", "scale=8:8:flags=area", "-frames:v", "1", "-pix_fmt", "rgb24", "-f", "rawvideo", "-")
		b, e := exec.CommandContext(ctx, "ffmpeg", args...).Output()
		if e != nil || len(b) != frameSize {
			return nil, fmt.Errorf("无法抽取参考画面")
		}
		signature = append(signature, b...)
		if duration == 0 {
			return signature, nil
		}
	}
	return signature, nil
}
func visualDistance(ref, clip []byte) float64 {
	// For a still reference use the closest sample. Videos compare in temporal order.
	sum := 0
	if len(ref) == frameSize {
		best := 255 * frameSize
		for offset := 0; offset < len(clip); offset += frameSize {
			n := 0
			for j, x := range ref {
				n += absDiff(x, clip[offset+j])
			}
			best = min(best, n)
		}
		sum = best
	} else {
		for j, x := range ref {
			sum += absDiff(x, clip[j])
		}
	}
	return math.Round(10000*float64(sum)/float64(len(ref)*255)) / 100
}
func absDiff(a, b byte) int {
	if a > b {
		return int(a - b)
	}
	return int(b - a)
}
func (db localLibrary) current(c localClip) bool {
	p := filepath.Join(db.Root, filepath.FromSlash(c.Rel))
	resolved, e := filepath.EvalSymlinks(p)
	if e != nil || resolved != p {
		return false
	}
	st, e := os.Stat(p)
	return e == nil && c.same(st)
}
func (db localLibrary) reference(s string) ([]byte, error) {
	for _, c := range db.Clips {
		if c.ID == s {
			if !db.current(c) {
				return nil, fmt.Errorf("参考文件已变动，请先刷新")
			}
			if len(c.Signature) == 0 {
				return nil, fmt.Errorf("参考视频没有可用的画面指纹")
			}
			return c.Signature, nil
		}
	}
	if !regular(s) || !contains(".png .jpg .jpeg .webp .bmp", strings.ToLower(filepath.Ext(s))) {
		return nil, fmt.Errorf("需要本库视频 ID 或本地参考图片")
	}
	path, e := filepath.Abs(s)
	if e != nil {
		return nil, e
	}
	return fingerprint(path, 0)
}

func terms(q string, vocab map[string][]string) [][]string {
	var all [][]string
	for _, term := range strings.Fields(strings.ToLower(q)) {
		group := []string{term}
		for name, words := range vocab {
			match := strings.EqualFold(name, term)
			for _, v := range words {
				match = match || strings.EqualFold(v, term)
			}
			if match {
				group = append(group, strings.ToLower(name))
				for _, v := range words {
					group = append(group, strings.ToLower(v))
				}
			}
		}
		all = append(all, group)
	}
	return all
}
func matches(text string, words [][]string) bool {
	text = strings.ToLower(text)
	for _, alternatives := range words {
		found := false
		for _, key := range alternatives {
			if strings.Contains(text, key) {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

type localQuery struct {
	name, id, similar, resolution, query string
	limit, offset                        int
	minSec, maxSec, distance             float64
}

func parseLocal(a []string) (localQuery, error) {
	q := localQuery{name: "default", limit: 5, distance: 100, maxSec: math.MaxFloat64}
	seen := map[string]bool{}
	var words []string
	for i := 0; i < len(a); i++ {
		flag := a[i]
		if !strings.HasPrefix(flag, "--") {
			words = append(words, flag)
			continue
		}
		i++
		if i == len(a) || seen[flag] || a[i] == "" || strings.HasPrefix(a[i], "--") {
			return q, fmt.Errorf("参数无效 %s", flag)
		}
		seen[flag] = true
		v := a[i]
		var e error
		switch flag {
		case "--source":
			if v != "local" {
				return q, fmt.Errorf("不能混用多个检索来源")
			}
		case "--index":
			q.name = v
		case "--id":
			q.id = v
		case "--similar":
			q.similar = v
		case "--resolution":
			q.resolution = v
		case "--label", "--tags", "--action", "--person", "--show":
			words = append(words, v)
		case "--limit":
			q.limit, e = strconv.Atoi(v)
		case "--offset":
			q.offset, e = strconv.Atoi(v)
		case "--min-seconds":
			q.minSec, e = seconds(v)
		case "--max-seconds":
			q.maxSec, e = seconds(v)
		case "--distance":
			q.distance, e = seconds(v)
		default:
			return q, fmt.Errorf("通用库不支持 %s，见 vcut help index", flag)
		}
		if e != nil {
			return q, e
		}
	}
	q.query = strings.Join(words, " ")
	if q.limit < 1 || q.limit > 50 || q.offset < 0 || q.distance > 100 || q.minSec > q.maxSec || seen["--distance"] && q.similar == "" {
		return q, fmt.Errorf("请检查分页、时长与距离条件")
	}
	return q, nil
}
func (db localLibrary) search(q localQuery) (M, error) {
	if (q.minSec > 0 || q.maxSec != math.MaxFloat64 || q.resolution != "") && !db.Probe {
		return nil, fmt.Errorf("请先运行 vcut index --refresh --name %s --probe", q.name)
	}
	type hit struct {
		c        localClip
		distance float64
	}
	var hits []hit
	var ref []byte
	if q.similar != "" {
		if !db.Visual {
			return nil, fmt.Errorf("请先运行 vcut index --refresh --name %s --visual", q.name)
		}
		var e error
		ref, e = db.reference(q.similar)
		if e != nil {
			return nil, e
		}
	}
	keys := terms(q.query, db.Vocabulary)
	for _, c := range db.Clips {
		if c.ID == q.similar || q.id != "" && c.ID != q.id || c.Seconds < q.minSec || c.Seconds > q.maxSec || q.maxSec != math.MaxFloat64 && c.Seconds == 0 || q.resolution != "" && q.resolution != c.Resolution {
			continue
		}
		if !matches(c.Rel+" "+strings.Join(db.Tags[c.ID], " "), keys) {
			continue
		}
		h := hit{c: c}
		if ref != nil {
			if len(c.Signature) == 0 {
				continue
			}
			h.distance = visualDistance(ref, c.Signature)
			if h.distance > q.distance {
				continue
			}
		}
		hits = append(hits, h)
	}
	if ref != nil {
		sort.SliceStable(hits, func(i, j int) bool { return hits[i].distance < hits[j].distance })
	}
	items := []M{}
	stale := 0
	pos := min(q.offset, len(hits))
	for pos < len(hits) && len(items) < q.limit {
		h := hits[pos]
		pos++
		c := h.c
		if !db.current(c) {
			stale++
			continue
		}
		row := M{"id": c.ID, "path": filepath.Join(db.Root, filepath.FromSlash(c.Rel))}
		if t := db.Tags[c.ID]; len(t) > 0 {
			row["tags"] = t
		}
		if c.Seconds > 0 {
			row["seconds"] = c.Seconds
			row["resolution"] = c.Resolution
			row["fps"] = c.FPS
		}
		if ref != nil {
			row["distance"] = h.distance
		}
		items = append(items, row)
	}
	out := M{"source": "local", "index": q.name, "indexedMatches": len(hits), "items": items}
	if pos < len(hits) {
		out["nextOffset"] = pos
	}
	if stale > 0 {
		out["skippedStale"] = stale
	}
	return out, nil
}
func localFind(a []string) int {
	q, e := parseLocal(a)
	if e != nil {
		return problem(2, "E_USAGE", e)
	}
	file, e := indexFile(q.name)
	if e != nil {
		return problem(2, "E_USAGE", e)
	}
	db, e := loadLibrary(file)
	if os.IsNotExist(e) {
		return problem(13, "E_INDEX", fmt.Errorf("未建库，先执行 vcut index <媒体目录> --name %s", q.name))
	}
	if e != nil {
		return problem(13, "E_INDEX", e)
	}
	out, e := db.search(q)
	if e != nil {
		return problem(12, "E_SEARCH", e)
	}
	return emit(out, 0)
}

// Preserve the original installed adapter even if its external disk is offline.
func useLocal(a []string) bool {
	for i, v := range a {
		if v == "--index" || v == "--source" && i+1 < len(a) && a[i+1] == "local" {
			return true
		}
	}
	for _, v := range a {
		if v == "--source" || v == "--root" {
			return false
		}
	}
	if os.Getenv("VCUT_MANJIAN_HOME") != "" || os.Getenv("MANJIAN_ROOT") != "" {
		return false
	}
	_, err := os.Lstat(filepath.Join(clipHome(), "manjian"))
	return os.IsNotExist(err)
}
