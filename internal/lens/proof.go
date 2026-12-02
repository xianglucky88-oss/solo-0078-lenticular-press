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
