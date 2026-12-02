package lens

import (
	"image/color"
	"math"
)

type linear [3]float64

func srgbToLinear(v float64) float64 {
	if v <= .04045 {
		return v / 12.92
	}
	return math.Pow((v+.055)/1.055, 2.4)
}
func linearToSRGB(v float64) uint8 {
	v = max(0, min(1, v))
	if v <= .0031308 {
		return uint8(math.Round(255 * 12.92 * v))
	}
	return uint8(math.Round(255 * (1.055*math.Pow(v, 1.0/2.4) - .055)))
}
func colorOf(v linear) color.NRGBA {
	return color.NRGBA{R: linearToSRGB(v[0]), G: linearToSRGB(v[1]), B: linearToSRGB(v[2]), A: 255}
}
func into(v color.Color) linear {
	r, g, b, _ := v.RGBA()
	return linear{srgbToLinear(float64(r) / 65535), srgbToLinear(float64(g) / 65535), srgbToLinear(float64(b) / 65535)}
}
func plus(dst *linear, value linear, w float64) {
	for c := range dst {
		dst[c] += value[c] * w
	}
}
