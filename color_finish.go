package main

import (
	"fmt"
	"math"
)

// Red, orange, yellow, green, cyan, blue, violet and magenta. Interpolate
// across the red seam as well as between adjacent bands.
type hueProfile [8]float64

var hueStops = [...]float64{0, 30, 60, 120, 180, 235, 275, 320, 360}

func hueBand(h float64) (int, int, float64) {
	for i := 0; i < 8; i++ {
		if h < hueStops[i+1] {
			return i, (i + 1) % 8, (h - hueStops[i]) / (hueStops[i+1] - hueStops[i])
		}
	}
	return 0, 1, 0
}
func hueDegrees(r, g, b, hi, ch float64) float64 {
	var h float64
	switch hi {
	case r:
		h = (g - b) / ch
		if h < 0 {
			h += 6
		}
	case g:
		h = 2 + (b-r)/ch
	default:
		h = 4 + (r-g)/ch
	}
	return h * 60
}
func (h *hueProfile) accumulate(p []byte) {
	r, g, b := float64(p[0]), float64(p[1]), float64(p[2])
	hi, lo := max(r, g, b), min(r, g, b)
	d := hi - lo
	if d < 5 {
		return
	}
	i, j, w := hueBand(hueDegrees(r, g, b, hi, d))
	h[i] += (1 - w) * d / 255
	h[j] += w * d / 255
}
func (h *hueProfile) normalize(n float64) {
	for i := range h {
		h[i] /= n
	}
}

type colorFinish struct {
	enabled        bool
	hue, sat, lum  hueProfile
	shadows, highs colorCast
	amount         float64
}

func makeFinish(src hueProfile, style *referenceStyle, base, ref colorStats) colorFinish {
	if style.Stage != 2 {
		return colorFinish{}
	}
	var f colorFinish
	f.enabled = true
	f.amount = (.62 + .28*unit(ref.Chroma*3)) * (1 - .14*unit(base.Black*4))
	// Bias underrepresented hues towards neighbouring reference peaks.
	for i, v := range style.Hues {
		prev, next := style.Hues[(i+7)%8], style.Hues[(i+1)%8]
		f.hue[i] = 8 * (next - prev) / (.04 + prev + next)
		f.sat[i] = bounded(.10+1.45*(v-src[i]), -.18, .32)
		f.lum[i] = bounded((v-src[i])*.19, -.026, .025)
	}
	// Restrict orange independently, even when the reference is dominated by red.
	f.hue[1] *= .20
	f.sat[1] *= .28
	f.lum[1] *= .25
	f.shadows = colorCast{bounded(ref.Bands[0].Red*.32-.021, -.062, .035), bounded(ref.Bands[0].Blue*.38+.028, -.04, .085)}
	f.highs = colorCast{bounded(ref.Bands[2].Red*.26+.028, -.035, .065), bounded(ref.Bands[2].Blue*.32-.019, -.05, .056)}
	return f
}
func fromHSL(h, s, l float64) (float64, float64, float64) {
	if h < 0 {
		h += 360
	} else if h >= 360 {
		h -= 360
	}
	c := (1 - math.Abs(2*l-1)) * s
	m := l - c/2
	h /= 60
	x := c * (1 - math.Abs(math.Mod(h, 2)-1))
	switch int(h) {
	case 0:
		return m + c, m + x, m
	case 1:
		return m + x, m + c, m
	case 2:
		return m, m + c, m + x
	case 3:
		return m, m + x, m + c
	case 4:
		return m + x, m, m + c
	default:
		return m + c, m, m + x
	}
}

// Evaluate two internal looks on the same Hald grid. Fold their mixture
// into one table for FFmpeg rather than quantising the video twice.
func (g colorGrade) finishPixel(r, green, b float64) (float64, float64, float64) {
	f := g.finish
	mix := float64(g.Strength) / 100
	g.finish.enabled = false
	g.Strength = 100
	x, y, z := g.pixel(r, green, b)
	a, c, d := x, y, z
	hi, lo := max(a, c, d), min(a, c, d)
	chroma := hi - lo
	// A feathered mask in the *source* avoids losing warm skin as the grade cools.
	skin := unit((r-b)*10) * unit((green-b+.03)*15) * unit((r-green+.015)*18) * unit((.6-r+b)*5) * unit((green-.08)*5)
	if chroma > 1e-5 {
		l := (hi + lo) / 2
		h := hueDegrees(a, c, d, hi, chroma)
		sat := unit(chroma / (1 - math.Abs(2*l-1)))
		i, j, w := hueBand(h)
		band := func(p hueProfile) float64 { return ((1-w)*p[i] + w*p[j]) * unit(chroma*9) }
		a, c, d = fromHSL(h+band(f.hue), unit(sat*(1+band(f.sat))), unit(l+band(f.lum)))
	}
	v := colorLuma(a, c, d)
	// S-shaped midtone contrast. Roll off bright values with continuous slope.
	target := v + .56*v*(1-v)*(2*v-1)*unit((v-.08)/.22)
	if target > .79 {
		t := target - .79
		target = .79 + t/(1+.98*t)
	}
	sh, hl := 4*v*(1-v)*(1-v), 4*v*v*(1-v)
	dr := sh*f.shadows.Red + hl*f.highs.Red
	db := sh*f.shadows.Blue + hl*f.highs.Blue
	dg := -(.2126*dr + .0722*db) / .7152
	weight := f.amount * (1 - .86*skin) * unit((v-.035)*8)
	merge := func(orig, first, styled, cast float64) float64 {
		applied := first + weight*(unit(styled+target-v+cast)-first)
		return unit(orig + mix*(1-.32*skin)*(applied-orig))
	}
	return merge(r, x, a, dr), merge(green, y, c, dg), merge(b, z, d, db)
}

// Full-range RGB highlights at two spatial scales. Screen compositing
// protects whites. Texture and local contrast operate on luma only.
func finishGraph(style *referenceStyle, strength, w, h int) string {
	if style == nil || style.Stage != 2 || strength == 0 {
		return ""
	}
	k := float64(strength) / 100
	graph := ""
	if style.Glow > 0 {
		sw, sh := max(2, w/4), max(2, h/4)
		sigma := max(.7, float64(sw)*.006)
		graph = fmt.Sprintf("format=gbrp,split=2[base][hi];[hi]scale=%d:%d:flags=area,format=gbrp,lutrgb=r='clip((val-166)*2.86,0,255)':g='clip((val-166)*2.86,0,255)':b='clip((val-166)*2.86,0,255)',split=2[small][wide];[small]gblur=sigma=%.4f[near];[wide]gblur=sigma=%.4f[far];[near][far]blend=all_mode=normal:all_opacity=0.62,scale=%d:%d:flags=bilinear,format=gbrp[halo];[base][halo]blend=all_mode=screen:all_opacity=%.5f,", sw, sh, sigma, sigma*4, w, h, k*style.Glow*.225)
	}
	return graph
}
func textureGraph(style *referenceStyle, strength int) string {
	if style == nil || style.Stage != 2 || strength == 0 {
		return ""
	}
	k := float64(strength) / 100
	graph := fmt.Sprintf(",unsharp=13:13:%.5f:5:5:0", .22*k)
	if style.Vignette > 0 {
		graph += fmt.Sprintf(",vignette=angle=%.6f:dither=0", .22*math.Sqrt(k*style.Vignette))
	}
	if grain := int(math.Round(8 * k * style.Grain)); grain > 0 {
		graph += fmt.Sprintf(",noise=c0s=%d:c0_seed=2718:c0f=u", grain)
	}
	// Preserve absolute black and soften the toe after sharpening and falloff.
	graph += fmt.Sprintf(",lutyuv=y='clip(val+%.6f*clip((val-16)/5,0,1)*clip((47-val)/21,0,1),16,235)'", 2.4*k)
	return graph
}
