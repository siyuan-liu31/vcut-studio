package main

import (
	"fmt"
	"math"
	"sort"
)

// Bound the two expensive steps independently: inference and per-frame ranking.
const maxVisionProbes = 3072
const maxVisionReferences = 512

type referenceScan struct {
	Samples int        `json:"samples"`
	Usable  int        `json:"usable"`
	Stats   colorStats `json:"stats"`
	Starts  []int      `json:"startFrames"`
	Probes  []int      `json:"probeFrames"`
}

func (r referenceScan) summary(s colorSource, a *adaptiveRecipe) M {
	m := M{"media": s.info, "stats": r.Stats, "samples": r.Samples, "usable": r.Usable, "start": s.start, "end": s.end, "representativeFrames": a.Style.Frames}
	if a.Vision != nil {
		m["startFrames"], m["probeFrames"] = r.Starts, r.Probes
		m["shots"], m["candidateCount"] = len(r.Starts), len(a.Reference)
	}
	return m
}

// Preserve one clean centre per shot before allocating extra probes to motion.
// For very long inputs spread the budget over the full timeline.
func thinIDs(ids []int, n int) []int {
	if len(ids) <= n {
		return ids
	}
	out := make([]int, n)
	for j := range n {
		out[j] = ids[(2*j+1)*len(ids)/(2*n)]
	}
	return out
}

func referenceProbes(obs []colorObservation, cuts []int, flash []bool, fps float64) []int {
	var centers, extra []int
	for i, start := range cuts {
		end := len(obs)
		if i+1 < len(cuts) {
			end = cuts[i+1]
		}
		var valid []int
		for j := start; j < end; j++ {
			s := obs[j].stats
			if !flash[j] && s.Black+s.White < .97 {
				valid = append(valid, j)
			}
		}
		if len(valid) == 0 {
			continue
		}
		center := valid[len(valid)/2]
		centers = append(centers, center)
		// Start a new interval on a significant change or after 1/3 second.
		// A minimum gap limits dense action to about eight probes per second.
		lo, hi := max(1, int(math.Round(fps/8))), max(1, int(math.Round(fps/3)))
		left := 0
		for j := 1; j <= len(valid); j++ {
			if j < len(valid) {
				first, last := valid[left], valid[j]
				if last-first < lo || (last-first < hi && colorDistance(&obs[first], &obs[last]) < .105) {
					continue
				}
			}
			id := valid[(left+j)/2]
			if id != center {
				extra = append(extra, id)
			}
			left = j
		}
	}
	centers = thinIDs(centers, maxVisionProbes)
	ids := append(centers, thinIDs(extra, maxVisionProbes-len(centers))...)
	sort.Ints(ids)
	return ids
}

// Unlike the matching score, the diversity distance is zero for identical
// frames. A missing person box never implies that a scene is unoccupied.
func diversity(a, b visualFrame, x, y colorStats) float64 {
	cos := dotVisual(a.Embedding, b.Embedding) / math.Sqrt(dotVisual(a.Embedding, a.Embedding)*dotVisual(b.Embedding, b.Embedding))
	gap := .55*max(0., 1-cos) + .6*colorMetric(x, y)
	for i, g := range a.Layout {
		gap += .12 * math.Abs(float64(g)-float64(b.Layout[i])) / 254
	}
	if p, q := a.Person, b.Person; len(p) > 0 && len(q) > 0 {
		gap += .13 * min(p[4], q[4]) * (math.Hypot(p[0]-q[0], p[1]-q[1]) + .65*math.Abs(math.Sqrt(p[2]*p[3])-math.Sqrt(q[2]*q[3])))
	}
	return gap
}

func selectVisualReferences(obs []colorObservation, cuts, ids []int, features []visualFrame) ([]int, []visualFrame) {
	// Choose the most representative probe per shot, then retain the most
	// dissimilar remaining views until their marginal distance is small.
	var seeds, extras []int
	type candidate struct {
		idx  int
		gain float64
	}
	var ranked []candidate
	distance := func(i, j int) float64 {
		return diversity(features[i], features[j], obs[ids[i]].stats, obs[ids[j]].stats)
	}
	for k, start := range cuts {
		end := len(obs)
		if k+1 < len(cuts) {
			end = cuts[k+1]
		}
		l, r := sort.SearchInts(ids, start), sort.SearchInts(ids, end)
		if l == r {
			continue
		}
		// Estimate the medoid against a bounded sample even for a long take.
		seed, best := l, math.Inf(1)
		n := min(12, r-l)
		for i := l; i < r; i++ {
			total := 0.
			for j := range n {
				total += distance(i, l+(2*j+1)*(r-l)/(2*n))
			}
			if total < best {
				best, seed = total, i
			}
		}
		seeds = append(seeds, seed)
		nearest := make([]float64, r-l)
		for i := range nearest {
			nearest[i] = math.Inf(1)
		}
		for step := 1; step < min(r-l, maxVisionReferences); step++ {
			idx, gain := l, 0.
			for i := l; i < r; i++ {
				d := min(nearest[i-l], distance(i, seed))
				nearest[i-l] = d
				if d > gain {
					idx, gain = i, d
				}
			}
			if gain < .085 {
				break
			}
			ranked = append(ranked, candidate{idx, gain})
			seed = idx
		}
	}
	seeds = thinIDs(seeds, maxVisionReferences)
	sort.SliceStable(ranked, func(i, j int) bool { return ranked[i].gain > ranked[j].gain })
	for _, item := range ranked[:min(len(ranked), maxVisionReferences-len(seeds))] {
		extras = append(extras, item.idx)
	}
	indexes := append(seeds, extras...)
	sort.Ints(indexes)
	selected := make([]int, len(indexes))
	out := make([]visualFrame, len(indexes))
	for i, j := range indexes {
		selected[i], out[i] = ids[j], features[j]
	}
	return selected, out
}

func (s colorSource) selectViews(obs []colorObservation, scan *referenceScan, flash []bool, mode, rotate string) ([]int, *visionProfile, error) {
	scan.Probes = referenceProbes(obs, scan.Starts, flash, s.info.FPS)
	if len(scan.Probes) == 0 {
		return nil, nil, fmt.Errorf("参考范围内没有有效的非闪光帧")
	}
	features, err := s.visualFeatures(scan.Probes, mode, rotate)
	if err != nil {
		return nil, nil, err
	}
	ids, frames := selectVisualReferences(obs, scan.Starts, scan.Probes, features)
	return ids, &visionProfile{mode, rotate, frames}, nil
}
