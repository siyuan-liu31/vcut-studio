package main

import (
	"fmt"
	"math"
)

// A recipe is independent of frame rate, resolution and shot order. Re-analyse
// the clean target on apply so retiming never replays stale shot boundaries.
type adaptiveRecipe struct {
	Vision    *visionProfile  `json:"vision,omitempty"`
	Style     *referenceStyle `json:"style,omitempty"`
	Version   int             `json:"version"`
	Strength  int             `json:"strength"`
	Reference []colorStats    `json:"reference"`
}

func (a adaptiveRecipe) validate() error {
	bad := fmt.Errorf("动态调色 JSON 参数无效，请重新运行 color match")
	if (a.Version == 4) != (a.Vision != nil) || a.Vision != nil && !a.Vision.valid(len(a.Reference)) {
		return bad
	}
	if a.Version == 3 || a.Version == 4 {
		if a.Style == nil || !a.Style.valid(len(a.Reference)) {
			return bad
		}
	} else if a.Version != 2 || a.Style != nil {
		return bad
	}
	if a.Strength < 0 || a.Strength > 100 || len(a.Reference) < 1 || len(a.Reference) > maxVisionReferences || (a.Version != 4 && len(a.Reference) > 32) {
		return bad
	}
	for _, s := range a.Reference {
		for _, n := range []float64{s.Luma, s.Chroma, s.Black, s.White, s.P10, s.P90} {
			if n < 0 || n > 1 {
				return bad
			}
		}
		if s.P90 < s.P10 || s.Black+s.White >= .97 {
			return bad
		}
		for _, c := range s.Bands {
			if math.Abs(c.Red) > 1 || math.Abs(c.Blue) > 1 {
				return bad
			}
		}
	}
	return nil
}

type colorObservation struct {
	stats colorStats
	hues  hueProfile
	// Spatial averages plus a brightness histogram distinguish cuts from
	// motion inside a shot without keeping decoded frames in memory.
	blocks [6 * 4 * 3]float32
	hist   [16]float32
}

func observeColor(f colorFrame) colorObservation {
	ob := colorObservation{stats: f.stats()}
	var count [24]int
	for i := 0; i < len(f.rgb); i += 3 {
		p := i / 3
		block := (p/f.w*4/f.h)*6 + p%f.w*6/f.w
		count[block]++
		ob.hues.accumulate(f.rgb[i : i+3])
		for j := 0; j < 3; j++ {
			ob.blocks[block*3+j] += float32(f.rgb[i+j])
		}
		y := (54*int(f.rgb[i]) + 183*int(f.rgb[i+1]) + 19*int(f.rgb[i+2])) >> 12
		ob.hist[y]++
	}
	for i := range ob.blocks {
		ob.blocks[i] /= float32(max(1, count[i/3]) * 255)
	}
	for i := range ob.hist {
		ob.hist[i] /= float32(f.w * f.h)
	}
	ob.hues.normalize(float64(f.w * f.h))
	return ob
}
func colorDistance(a, b *colorObservation) float64 {
	var spatial, hist float64
	for j, v := range a.blocks {
		spatial += math.Abs(float64(v - b.blocks[j]))
	}
	for j, v := range a.hist {
		hist += math.Abs(float64(v - b.hist[j]))
	}
	d := spatial / float64(len(a.blocks))
	return d + math.Min(.12*hist, d*.95)
}

type adaptivePlan struct {
	vision     []visualShot
	recipe     adaptiveRecipe
	grades     []colorGrade
	shots      []int
	flashes    int
	fps, delay float64
	anchors    []int
}

// A brief excursion that returns to the same image is an effect, not two
// transitions. Never average across a confirmed cut.
func findColorShots(obs []colorObservation, fps float64) ([]int, []bool) {
	cuts := []int{0}
	flash := make([]bool, len(obs))
	maxFlash := max(1, int(math.Round(.09*fps)))
	for i := 1; i < len(obs); i++ {
		d := colorDistance(&obs[i-1], &obs[i])
		if d < .21 {
			continue
		}
		end := i
		for j := i + 1; j <= min(i+maxFlash, len(obs)-1); j++ {
			if colorDistance(&obs[i-1], &obs[j]) < min(.115, .38*d) && colorDistance(&obs[j-1], &obs[j]) > .16 {
				end = j
				break
			}
		}
		if end > i {
			for j := i; j < end; j++ {
				flash[j] = true
			}
			i = end
			continue
		}
		// Suppress continuous pans and fades with comparable motion on both sides.
		prev, next := 0., 0.
		if i >= 2 {
			prev = colorDistance(&obs[i-2], &obs[i-1])
		}
		if i+1 < len(obs) {
			next = colorDistance(&obs[i], &obs[i+1])
		}
		if d > .38 || d > 1.55*max(prev, next) {
			cuts = append(cuts, i)
		}
	}
	return cuts, flash
}

func addStats(sum *colorStats, s colorStats, w float64) {
	sum.Luma += s.Luma * w
	sum.P10 += s.P10 * w
	sum.P90 += s.P90 * w
	sum.Chroma += s.Chroma * w
	sum.Black += s.Black * w
	sum.White += s.White * w
	for j, c := range s.Bands {
		sum.Bands[j].Red += c.Red * w
		sum.Bands[j].Blue += c.Blue * w
	}
}
func blendStats(a, b colorStats, weight float64) colorStats {
	var s colorStats
	addStats(&s, a, 1-weight)
	addStats(&s, b, weight)
	return s
}

// Retain a shared palette while giving more weight to reference frames
// with compatible lighting, contrast and chroma. Never follow reference cuts.
func (a adaptiveRecipe) target(shot, global colorStats) colorStats {
	var close colorStats
	total := 0.
	for _, s := range a.Reference {
		y := (s.Luma - shot.Luma) / .17
		c := (s.Chroma - shot.Chroma) / .24
		span := (s.P90 - s.P10 - shot.P90 + shot.P10) / .34
		w := math.Exp(-.5 * (y*y + c*c + span*span))
		addStats(&close, s, w)
		total += w
	}
	return blendStats(global, blendStats(colorStats{}, close, 1/total), .55)
}

func adaptiveGrade(src, ref colorStats, strength int) colorGrade {
	g := matchColor(src, ref)
	g.Strength = strength
	g.local = true
	// Preserve intended low/high key lighting, line art and specular detail.
	g.Exposure *= .76 - .36*unit(math.Abs(src.Luma-.42)*2.5)
	g.Contrast = 1 + .68*(g.Contrast-1)
	dark := max(unit(src.Black/.04), unit((.11-src.P10)/.055))
	g.Contrast -= dark * max(g.Contrast-1.02, 0)
	g.Exposure += dark * max(-.17-g.Exposure, 0)
	bright := max(unit(src.White/.02), unit((src.P90-.84)/.08))
	g.Contrast -= bright * max(g.Contrast-1.04, 0)
	g.Exposure -= bright * max(g.Exposure-.16, 0)
	g.Saturation = 1 + (g.Saturation-1)*(.85-.48*unit(src.Chroma*2))
	return g
}

func makeAdaptivePlan(obs []colorObservation, fps float64, a adaptiveRecipe) *adaptivePlan {
	return planWithVision(obs, fps, a, nil)
}
func planWithVision(obs []colorObservation, fps float64, a adaptiveRecipe, shots []visualShot) *adaptivePlan {
	cuts, flash := findColorShots(obs, fps)
	p := &adaptivePlan{vision: shots, recipe: a, shots: cuts, grades: make([]colorGrade, len(obs)), fps: fps}
	radius := max(1, int(math.Round(fps*.32)))
	global := trimColorStats(a.Reference)
	for shot, start := range cuts {
		end := len(obs)
		if shot+1 < len(cuts) {
			end = cuts[shot+1]
		}
		rows := make([]colorStats, 0, end-start)
		for j := start; j < end; j++ {
			s := obs[j].stats
			if flash[j] {
				p.flashes++
				continue
			}
			if s.Black+s.White < .97 {
				rows = append(rows, s)
			}
		}
		if len(rows) == 0 {
			if a.Version == 3 || a.Version == 4 {
				p.anchors = append(p.anchors, -1)
			}
			for j := start; j < end; j++ {
				p.grades[j] = neutralGrade()
			}
			continue
		}
		base := trimColorStats(rows)
		if a.Version == 3 || a.Version == 4 {
			p.gradeShot(obs, flash, start, end, base, radius)
			continue
		}
		ref := a.target(base, global)
		for j := start; j < end; j++ {
			var avg colorStats
			total := 0.
			for k := max(start, j-radius); k <= min(end-1, j+radius); k++ {
				s := obs[k].stats
				if flash[k] || s.Black+s.White >= .97 {
					continue
				}
				t := float64(j-k) / float64(radius+1)
				w := .5 + .5*math.Cos(math.Pi*t)
				addStats(&avg, s, w)
				total += w
			}
			local := base
			if total > 0 {
				local = blendStats(base, blendStats(colorStats{}, avg, 1/total), .32)
			}
			if flash[j] && j > start {
				p.grades[j] = p.grades[j-1]
				continue
			}
			p.grades[j] = adaptiveGrade(local, ref, a.Strength)
		}
	}
	return p
}

func (p adaptivePlan) summary() M {
	result := M{"frames": len(p.grades), "shots": len(p.shots), "startFrames": p.shots, "transientFrames": p.flashes, "smoothRadiusMs": 320, "protection": "warm, saturated, near-black, highlights"}
	if p.recipe.Style != nil {
		if p.vision != nil {
			result["visualShots"] = p.vision
			result["visionMode"] = p.recipe.Vision.Mode
		}
		result["stage"] = p.recipe.Style.Stage
		result["topK"] = min(3, len(p.recipe.Reference))
		result["shotAnchorFrames"] = p.anchors
		result["shotWeight"] = .8
	}
	return result
}
