package main

import (
	"fmt"
	"math"
	"sort"
)

type referenceStyle struct {
	Stage    int        `json:"stage"`
	Frames   []int      `json:"frames"`
	Hues     hueProfile `json:"hues"`
	Light    []float64  `json:"light"`
	Glow     float64    `json:"glow"`
	Grain    float64    `json:"grain"`
	Vignette float64    `json:"vignette"`
}

func (s referenceStyle) valid(n int) bool {
	if (s.Stage != 1 && s.Stage != 2) || len(s.Frames) != n || len(s.Light) != n {
		return false
	}
	for j, v := range s.Frames {
		if v < 0 || j > 0 && v <= s.Frames[j-1] || math.Abs(s.Light[j]) > .15 {
			return false
		}
	}
	for _, v := range []float64{s.Glow, s.Grain, s.Vignette} {
		if v < 0 || v > 1 {
			return false
		}
	}
	for _, v := range s.Hues {
		if v < 0 || v > 1 {
			return false
		}
	}
	return true
}

func colorMetric(x, y colorStats) float64 {
	sq := func(v float64) float64 { return v * v }
	d := sq(x.Luma-y.Luma) + .45*sq(x.P10-y.P10) + .45*sq(x.P90-y.P90) + .55*sq(x.Chroma-y.Chroma) + .35*sq(x.Black-y.Black) + .35*sq(x.White-y.White)
	for i, c := range x.Bands {
		d += .22 * (sq(c.Red-y.Bands[i].Red) + sq(c.Blue-y.Bands[i].Blue))
	}
	return d
}

func closestFrame(q colorStats, ids []int, obs []colorObservation) (int, float64) {
	id, best := ids[0], math.Inf(1)
	for _, j := range ids {
		if d := colorMetric(q, obs[j].stats); d < best {
			id, best = j, d
		}
	}
	return id, best
}

// Deterministic farthest-first seeding, then choose the real frame closest
// to each cluster mean. For this squared metric it minimizes total cost.
func representativeFrames(ids []int, obs []colorObservation, count int) []int {
	centers := []int{ids[len(ids)/2]}
	nearest := make([]float64, len(ids))
	for len(centers) < count {
		far, maxDist := 0, 0.
		for j, id := range ids {
			d := colorMetric(obs[id].stats, obs[centers[len(centers)-1]].stats)
			if len(centers) == 1 || d < nearest[j] {
				nearest[j] = d
			}
			if nearest[j] > maxDist {
				far, maxDist = id, nearest[j]
			}
		}
		if maxDist < 1e-10 {
			break
		}
		centers = append(centers, far)
	}
	for range 18 {
		groups := make(map[int][]int, len(centers))
		for _, j := range ids {
			id, _ := closestFrame(obs[j].stats, centers, obs)
			groups[id] = append(groups[id], j)
		}
		changed := false
		for i, id := range centers {
			bin := groups[id]
			if len(bin) == 0 {
				continue
			}
			var mean colorStats
			for _, j := range bin {
				addStats(&mean, obs[j].stats, 1/float64(len(bin)))
			}
			med, _ := closestFrame(mean, bin, obs)
			if med != id {
				centers[i] = med
				changed = true
			}
		}
		if !changed {
			break
		}
	}
	sort.Ints(centers)
	return centers
}

func (s colorSource) scanReference(stage int, mode, rotate string) (*adaptiveRecipe, referenceScan, error) {
	var scan referenceScan
	obs, e := s.observeFrames(0)
	if e != nil {
		return nil, scan, e
	}
	var ids []int
	var rows []colorStats
	style := &referenceStyle{Stage: stage}
	for j, f := range obs {
		if f.stats.Black+f.stats.White >= .97 {
			continue
		}
		ids = append(ids, j)
		rows = append(rows, f.stats)
		for i, x := range f.hues {
			style.Hues[i] += x
		}
	}
	if len(ids) == 0 {
		return nil, scan, fmt.Errorf("参考范围内没有可用画面")
	}
	for j := range style.Hues {
		style.Hues[j] /= float64(len(ids))
	}
	global := trimColorStats(rows)
	cuts, flash := findColorShots(obs, s.info.FPS)
	scan = referenceScan{Samples: len(obs), Usable: len(ids), Stats: global, Starts: cuts}
	a := &adaptiveRecipe{Version: 3, Strength: 100, Style: style}
	if mode != "" {
		style.Frames, a.Vision, e = s.selectViews(obs, &scan, flash, mode, rotate)
		if e != nil {
			return nil, scan, e
		}
		a.Version = 4
	} else {
		count := min(len(ids), max(4, min(32, int(math.Round(s.end-s.start)))))
		style.Frames = representativeFrames(ids, obs, count)
	}
	for _, id := range style.Frames {
		a.Reference = append(a.Reference, obs[id].stats)
		j := sort.SearchInts(cuts, id+1) - 1
		start, end := cuts[j], len(obs)
		if j+1 < len(cuts) {
			end = cuts[j+1]
		}
		radius := max(1, int(math.Round(.45*s.info.FPS)))
		from, to := max(start, id-radius), min(end, id+radius+1)
		avg := 0.
		for _, f := range obs[from:to] {
			avg += f.stats.Luma / float64(to-from)
		}
		style.Light = append(style.Light, bounded((obs[id].stats.Luma-avg)*.9, -.15, .15))
	}
	style.Glow = unit(.25 + .45*global.P90 + .4*global.Chroma)
	style.Grain = .25
	style.Vignette = unit(.22 + .6*(global.P90-global.P10))
	return a, scan, nil
}

type referenceMix struct {
	stats   colorStats
	light   float64
	nearest int
}

func (a adaptiveRecipe) matchFrame(s colorStats) referenceMix { return a.rankFrame(s, nil) }
func (a adaptiveRecipe) rankFrame(s colorStats, costs []float64) referenceMix {
	var ids [3]int
	d := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	for j, r := range a.Reference {
		gap := colorMetric(s, r)
		if costs != nil {
			gap = .6*gap + costs[j]
		}
		if gap >= d[2] {
			continue
		}
		i := 2
		for i > 0 && gap < d[i-1] {
			d[i], ids[i] = d[i-1], ids[i-1]
			i--
		}
		d[i], ids[i] = gap, j
	}
	out := referenceMix{nearest: a.Style.Frames[ids[0]]}
	var sum float64
	for i := range min(3, len(a.Reference)) {
		w := math.Exp(-(d[i] - d[0]) / .02)
		sum += w
		addStats(&out.stats, a.Reference[ids[i]], w)
		out.light += w * a.Style.Light[ids[i]]
	}
	out.stats = blendStats(colorStats{}, out.stats, 1/sum)
	out.light /= sum
	return out
}

func (p *adaptivePlan) gradeShot(obs []colorObservation, flash []bool, start, end int, base colorStats, radius int) {
	a := p.recipe
	var costs []float64
	if p.vision != nil {
		costs = p.vision[len(p.anchors)].costs
	}
	anchor := a.rankFrame(base, costs)
	p.anchors = append(p.anchors, anchor.nearest)
	matches := make([]referenceMix, end-start)
	var hues hueProfile
	for j := start; j < end; j++ {
		matches[j-start] = a.rankFrame(obs[j].stats, costs)
		for i, x := range obs[j].hues {
			hues[i] += x / float64(end-start)
		}
	}
	finish := makeFinish(hues, a.Style, base, anchor.stats)
	for j := start; j < end; j++ {
		if flash[j] && j > start {
			p.grades[j] = p.grades[j-1]
			continue
		}
		var source, ref colorStats
		total, light := 0., 0.
		for k := max(start, j-radius); k <= min(end-1, j+radius); k++ {
			s := obs[k].stats
			if flash[k] || s.Black+s.White >= .97 {
				continue
			}
			w := .5 + .5*math.Cos(math.Pi*float64(j-k)/float64(radius+1))
			total += w
			addStats(&source, s, w)
			addStats(&ref, matches[k-start].stats, w)
			light += w * matches[k-start].light
		}
		local, chosen, l := base, anchor.stats, anchor.light
		if total > 0 {
			local = blendStats(base, blendStats(colorStats{}, source, 1/total), .32)
			chosen = blendStats(anchor.stats, blendStats(colorStats{}, ref, 1/total), .2)
			l = .8*anchor.light + .2*light/total
		}
		g := adaptiveGrade(local, chosen, a.Strength)
		if a.Style.Stage == 2 {
			g.finish = finish
			g.Exposure += l * .65
		}
		p.grades[j] = g
	}
}
