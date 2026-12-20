package main

import (
	"bytes"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/jpeg"
	"math"
	"os/exec"
	"slices"
	"strings"
)

//go:embed color_preview.html
var colorPreviewHTML string

func previewJPG(f colorFrame, g colorGrade, style *referenceStyle) (string, error) {
	img := image.NewRGBA(image.Rect(0, 0, f.w, f.h))
	for i, j := 0, 0; i < len(f.rgb); i, j = i+3, j+4 {
		x, y, z := float64(f.rgb[i])/255, float64(f.rgb[i+1])/255, float64(f.rgb[i+2])/255
		x, y, z = g.pixel(x, y, z)
		img.Pix[j] = byte(math.Round(x * 255))
		img.Pix[j+1] = byte(math.Round(y * 255))
		img.Pix[j+2] = byte(math.Round(z * 255))
		img.Pix[j+3] = 255
	}
	if style != nil && style.Stage == 2 && g.Strength > 0 {
		// Use the actual spatial filters at preview resolution, including the two glow radii.
		filter := "[0:v]" + finishGraph(style, g.Strength, f.w, f.h) + "scale=out_color_matrix=bt709:out_range=tv,format=yuv420p" + textureGraph(style, g.Strength) + ",scale=in_color_matrix=bt709:in_range=tv,format=rgba[p]"
		cmd := exec.Command("ffmpeg", "-v", "error", "-nostdin", "-filter_complex_threads", "2", "-f", "rawvideo", "-pixel_format", "rgba", "-video_size", fmt.Sprintf("%dx%d", f.w, f.h), "-i", "pipe:0", "-filter_complex", filter, "-map", "[p]", "-frames:v", "1", "-f", "rawvideo", "-")
		cmd.Stdin = bytes.NewReader(img.Pix)
		buf, e := cmd.Output()
		if e != nil {
			return "", mediaError(e)
		}
		if len(buf) != len(img.Pix) {
			return "", fmt.Errorf("空间滤镜预览帧不完整")
		}
		img.Pix = buf
	}
	var b bytes.Buffer
	if e := jpeg.Encode(&b, img, &jpeg.Options{Quality: 94}); e != nil {
		return "", e
	}
	return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(b.Bytes()), nil
}

func colorPreview(frames, refs []colorFrame, g colorGrade, n int, plan *adaptivePlan) ([]byte, error) {
	return colorPreviewNamed(frames, refs, g, n, plan, "")
}
func colorPreviewNamed(frames, refs []colorFrame, g colorGrade, n int, plan *adaptivePlan, name string) ([]byte, error) {
	strengths := make([]int, n+1)
	for i := 1; i <= n; i++ {
		strengths[i] = int(math.Round(float64(i) * 100 / float64(n)))
	}
	if !slices.Contains(strengths, g.Strength) {
		strengths = append(strengths, g.Strength)
		slices.Sort(strengths)
	}
	var style *referenceStyle
	if plan != nil {
		style = plan.recipe.Style
	}
	rows := make([]M, 0, len(frames))
	for _, f := range frames {
		images := make([]string, len(strengths))
		for j, s := range strengths {
			variant := g
			if plan != nil {
				idx := min(len(plan.grades)-1, max(0, int(math.Ceil(f.t*plan.fps))-1))
				variant = plan.grades[idx]
			}
			variant.Strength = s
			jpg, err := previewJPG(f, variant, style)
			if err != nil {
				return nil, err
			}
			images[j] = jpg
		}
		rows = append(rows, M{"t": f.t, "images": images})
	}
	refRows := make([]M, 0, len(refs))
	for _, f := range refs {
		jpg, err := previewJPG(f, colorGrade{}, nil)
		if err != nil {
			return nil, err
		}
		refRows = append(refRows, M{"t": f.t, "image": jpg})
	}
	var saved any = g
	if plan != nil {
		saved = plan.recipe
	}
	data, err := json.Marshal(M{"styleName": name, "grade": saved, "strengths": strengths, "rows": rows, "refs": refRows})
	if err != nil {
		return nil, err
	}
	return []byte(strings.Replace(colorPreviewHTML, "/*SHOT_DATA*/", string(data), 1)), nil
}
