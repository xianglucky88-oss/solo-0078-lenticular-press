package lens

import (
	"image"
	"image/color"
	"math"
)

type integral struct {
	sum   linear
	light float64
}

func proofRow(target, aperture *image.NRGBA, y int, row []pixel, window []float64, radius int) {
	prefix := make([]integral, len(row)+1)
	for x, p := range row {
		prefix[x+1] = prefix[x]
		w := window[x]
		prefix[x+1].light += w
		plus(&prefix[x+1].sum, p.color, w)
		q := uint8(math.Round(255 * max(0, min(1, w))))
		aperture.SetNRGBA(x, y, color.NRGBA{R: q, G: q, B: q, A: 255})
	}
	for x := range row {
		lo, hi := max(0, x-radius), min(len(row), x+radius+1)
		total := prefix[hi].light - prefix[lo].light
		if total <= 1e-12 {
			continue
		}
		var blend linear
		for c := range blend {
			blend[c] = (prefix[hi].sum[c] - prefix[lo].sum[c]) / total
		}
		target.SetNRGBA(x, y, colorOf(blend))
	}
}

// scratchedProofRow 以未遮挡光窗为分母：划痕造成的亮度损失保留在校样里，
// 不向无遮挡归一。
func scratchedProofRow(target *image.NRGBA, y int, row []pixel, eff, window []float64, radius int) {
	prefix := make([]integral, len(row)+1)
	clear := make([]float64, len(row)+1)
	for x, p := range row {
		prefix[x+1] = prefix[x]
		w := eff[x]
		prefix[x+1].light += w
		plus(&prefix[x+1].sum, p.color, w)
		clear[x+1] = clear[x] + window[x]
	}
	for x := range row {
		lo, hi := max(0, x-radius), min(len(row), x+radius+1)
		total := clear[hi] - clear[lo]
		if total <= 1e-12 {
			continue
		}
		var blend linear
		for c := range blend {
			blend[c] = (prefix[hi].sum[c] - prefix[lo].sum[c]) / total
		}
		target.SetNRGBA(x, y, colorOf(blend))
	}
}

// remainingRow 绘制剩余光窗：实测区为灰阶，受未测区影响的像素以橙色区分。
func remainingRow(target *image.NRGBA, y int, eff []float64, unm []bool) {
	for x, w := range eff {
		q := uint8(math.Round(255 * max(0, min(1, w))))
		c := color.NRGBA{R: q, G: q, B: q, A: 255}
		if unm[x] {
			c = color.NRGBA{R: 255, G: q, B: 0, A: 255}
		}
		target.SetNRGBA(x, y, c)
	}
}
