package main

import (
	"bufio"
	"fmt"
	"io"
	"math"
	"sort"
)

// An SDR look is independent of source dimensions and timing. Targets are
// graded in nonlinear RGB. The two chroma axes are R-Y and B-Y respectively.
type colorCast struct {
	Red  float64 `json:"red"`
	Blue float64 `json:"blue"`
}
type colorGrade struct {
	local      bool
	finish     colorFinish
	Version    int       `json:"version"`
	Strength   int       `json:"strength"`
	Exposure   float64   `json:"exposure"`
	Contrast   float64   `json:"contrast"`
	Saturation float64   `json:"saturation"`
	Shadows    colorCast `json:"shadows"`
	Midtones   colorCast `json:"midtones"`
	Highlights colorCast `json:"highlights"`
	Protect    float64   `json:"protect"`
}

func neutralGrade() colorGrade {
	return colorGrade{Version: 1, Strength: 100, Contrast: 1, Saturation: 1, Protect: .65}
}

func (g colorGrade) validate() error {
	if g.Version != 1 || g.Strength < 0 || g.Strength > 100 || math.Abs(g.Exposure) > 2 || g.Contrast < .5 || g.Contrast > 1.6 || g.Saturation < 0 || g.Saturation > 2 || g.Protect < 0 || g.Protect > 1 {
		return fmt.Errorf("调色参数超出范围，见 vcut help color")
	}
	for _, c := range []colorCast{g.Shadows, g.Midtones, g.Highlights} {
		if math.Abs(c.Red) > .25 || math.Abs(c.Blue) > .25 {
			return fmt.Errorf("偏色量需在 -0.25 到 0.25 之间")
		}
	}
	return nil
}

type colorStats struct {
	Luma   float64      `json:"luma"`
	P10    float64      `json:"p10"`
	P90    float64      `json:"p90"`
	Chroma float64      `json:"chroma"`
	Black  float64      `json:"blackFraction"`
	White  float64      `json:"whiteFraction"`
	Bands  [3]colorCast `json:"casts"`
}
type colorFrame struct {
	w, h int
	t    float64
	rgb  []byte
}

func bounded(v, lo, hi float64) float64 { return max(lo, min(v, hi)) }
func unit(v float64) float64            { return bounded(v, 0, 1) }
func colorLuma(r, g, b float64) float64 { return .2126*r + .7152*g + .0722*b }
func toneWeights(y float64) [3]float64 {
	// Quadratic blending avoids discontinuities at the band boundaries.
	return [3]float64{(1 - y) * (1 - y), 2 * y * (1 - y), y * y}
}
func (f colorFrame) stats() colorStats {
	var s colorStats
	var hist [256]int
	var weights [3]float64
	// Exclude near-black letterboxing from statistics only. Retain the entire
	// image in the preview and render. Black artwork still affects clipping QA.
	total, used := len(f.rgb)/3, 0
	for i := 0; i < len(f.rgb); i += 3 {
		r, g, b := float64(f.rgb[i])/255, float64(f.rgb[i+1])/255, float64(f.rgb[i+2])/255
		y := colorLuma(r, g, b)
		if y < .02 {
			s.Black++
		}
		if y > .98 {
			s.White++
		}
		if max(r, g, b) < .018 {
			continue
		}
		used++
		hist[int(math.Round(y*255))]++
		s.Luma += y
		c := max(r, g, b) - min(r, g, b)
		s.Chroma += c
		// A bright costume or a large saturated background should not turn
		// every other object that color. Favor moderately colored pixels.
		weight := 4 * y * (1 - y) / (1 + 12*c*c)
		for j, a := range toneWeights(y) {
			w := weight * a * a
			s.Bands[j].Red += (r - y) * w
			s.Bands[j].Blue += (b - y) * w
			weights[j] += w
		}
	}
	s.Black /= float64(total)
	s.White /= float64(total)
	if used == 0 {
		return s
	}
	s.Luma /= float64(used)
	s.Chroma /= float64(used)
	for j, w := range weights {
		s.Bands[j].Red /= max(w, 1e-8)
		s.Bands[j].Blue /= max(w, 1e-8)
	}
	percentile := func(q float64) float64 {
		n := int(math.Ceil(float64(used) * q))
		for i, k := range hist {
			n -= k
			if n <= 0 {
				return float64(i) / 255
			}
		}
		return 1
	}
	s.P10 = percentile(.10)
	s.P90 = percentile(.90)
	return s
}

// Give each sampled time equal influence. Drop fades, then trim the extremes
// independently for each statistic to suppress flashes and brief color cuts.
func summarizeColor(frames []colorFrame) (colorStats, int) {
	var rows []colorStats
	for _, f := range frames {
		s := f.stats()
		if s.Black+s.White < .97 {
			rows = append(rows, s)
		}
	}
	used := len(rows)
	if used == 0 {
		for _, f := range frames {
			rows = append(rows, f.stats())
		}
	}
	return trimColorStats(rows), used
}

func trimColorStats(rows []colorStats) colorStats {
	avg := func(get func(colorStats) float64) float64 {
		a := make([]float64, len(rows))
		for i, r := range rows {
			a[i] = get(r)
		}
		sort.Float64s(a)
		k := len(a) / 6
		var sum float64
		for _, x := range a[k : len(a)-k] {
			sum += x
		}
		return sum / float64(len(a)-2*k)
	}
	var out colorStats
	out.Luma = avg(func(s colorStats) float64 { return s.Luma })
	out.P10 = avg(func(s colorStats) float64 { return s.P10 })
	out.P90 = avg(func(s colorStats) float64 { return s.P90 })
	out.Chroma = avg(func(s colorStats) float64 { return s.Chroma })
	out.Black = avg(func(s colorStats) float64 { return s.Black })
	out.White = avg(func(s colorStats) float64 { return s.White })
	for j := range out.Bands {
		out.Bands[j].Red = avg(func(s colorStats) float64 { return s.Bands[j].Red })
		out.Bands[j].Blue = avg(func(s colorStats) float64 { return s.Bands[j].Blue })
	}
	return out
}

func matchColor(src, ref colorStats) colorGrade {
	g := neutralGrade()
	odds := func(y float64) float64 { return (.05 + y) / (1.05 - y) }
	g.Exposure = bounded(math.Log2(odds(ref.Luma)/odds(src.Luma)), -.92, .92)
	g.Contrast = bounded((.23+ref.P90-ref.P10)/(.23+src.P90-src.P10), .76, 1.34)
	g.Saturation = bounded((.10+ref.Chroma)/(.10+src.Chroma), .68, 1.50)
	for j, p := range []*colorCast{&g.Shadows, &g.Midtones, &g.Highlights} {
		p.Red = bounded(ref.Bands[j].Red-src.Bands[j].Red, -.115, .115)
		p.Blue = bounded(ref.Bands[j].Blue-src.Bands[j].Blue, -.115, .115)
	}
	return g
}

func (g colorGrade) pixel(r, green, b float64) (float64, float64, float64) {
	if g.finish.enabled && g.Strength != 0 {
		return g.finishPixel(r, green, b)
	}
	y := colorLuma(r, green, b)
	if g.Strength == 0 || y <= 0 || y >= 1 {
		return r, green, b
	}
	// Logistic exposure/contrast fixes the black and white endpoints.
	target := 1 / (1 + math.Pow((1-y)/y, g.Contrast)*math.Exp2(-g.Exposure))
	w := toneWeights(y)
	high := max(r, green, b)
	c := high - min(r, green, b)
	warm := unit((r-green)*12) * unit((r-b)*14) * unit((y-.12)*5)
	guard := g.Protect * max(warm, unit((c-.30)*2))
	if g.local {
		// Soft colour masks act per pixel, with no hard edges or object labels.
		warmTone := unit((r-b)*9) * unit((r-green+.015)*18) * unit((green-b+.05)*12) * unit((y-.09)*6)
		vivid := unit((c - .32) * 2.4)
		ends := max(unit((.15-y)/.12), unit((y-.76)/.21))
		guard = max(guard, max(.85*warmTone, max(.8*vivid, .95*ends)))
		target = y + (target-y)*(1-max(.55*warmTone, max(.36*vivid, .86*ends)))
	}
	shift := 4 * target * (1 - target) * (1 - guard)
	sat := 1 + (g.Saturation-1)*(1-guard)
	dr := sat*(r-y) + shift*(g.Shadows.Red*w[0]+g.Midtones.Red*w[1]+g.Highlights.Red*w[2])
	db := sat*(b-y) + shift*(g.Shadows.Blue*w[0]+g.Midtones.Blue*w[1]+g.Highlights.Blue*w[2])
	dg := -(.2126*dr + .0722*db) / .7152
	// Scale chroma as one vector to fit the gamut, preserving hue.
	scale := 1.
	if lo := min(dr, dg, db); lo < -target {
		scale = -target / lo
	}
	if hi := max(dr, dg, db); hi > 1-target {
		scale = min(scale, (1-target)/hi)
	}
	mix := float64(g.Strength) / 100
	channel := func(x, d float64) float64 { return unit(x + mix*(target+scale*d-x)) }
	return channel(r, dr), channel(green, dg), channel(b, db)
}

func (g colorGrade) cube(out io.Writer) error {
	const size = 33
	w := bufio.NewWriter(out)
	fmt.Fprintf(w, "TITLE \"VCut SDR\"\nLUT_3D_SIZE %d\n", size)
	for b := 0; b < size; b++ {
		for green := 0; green < size; green++ {
			for r := 0; r < size; r++ {
				x, y, z := g.pixel(float64(r)/(size-1), float64(green)/(size-1), float64(b)/(size-1))
				fmt.Fprintf(w, "%.7f %.7f %.7f\n", x, y, z)
			}
		}
	}
	return w.Flush()
}
