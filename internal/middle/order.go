package middle

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
)

// Subsamples is the number of area samples used on each axis inside one
// original pixel. Sixteen gives 256 equal-area samples per pixel; geometry
// in the verification order is aligned to this grid.
const Subsamples = 16

const (
	surfaceBackground = 1
	surfacePillar     = 2
	surfacePlaque     = 3
	surfaceBlack      = 4
)

// LensSpec is the unchanged physical lenticular slot specification.
type LensSpec struct {
	DPI      float64 `json:"dpi"`
	LPI      float64 `json:"lpi"`
	Slant    float64 `json:"slant"`
	Phase    float64 `json:"phase"`
	Offset   float64 `json:"offset"`
	Observer int     `json:"observer"`
}

// Pair is an explicitly confirmed correspondence between pixels on the two
// endpoint originals.
type Pair struct {
	LX      int    `json:"lx"`
	LY      int    `json:"ly"`
	RX      int    `json:"rx"`
	RY      int    `json:"ry"`
	Surface string `json:"surface,omitempty"`
}

// Order is the complete work order. PNG fields are standard base64 in JSON.
// Depth is a common positive distance scale (smaller means nearer).
// DisparityLeft points from a left pixel to its right correspondence.
// DisparityRight points from a right pixel to its left correspondence.
type Order struct {
	Width          int            `json:"width"`
	Height         int            `json:"height"`
	Ratio          float64        `json:"ratio"`
	Lens           LensSpec       `json:"lens"`
	LeftPNG        []byte         `json:"left_png"`
	RightPNG       []byte         `json:"right_png"`
	DepthLeft      []float64      `json:"depth_left"`
	DepthRight     []float64      `json:"depth_right"`
	DisparityLeft  []float64      `json:"disparity_left"`
	DisparityRight []float64      `json:"disparity_right"`
	ValidLeft      []bool         `json:"valid_left"`
	ValidRight     []bool         `json:"valid_right"`
	SurfaceLeft    []int          `json:"surface_left"`
	SurfaceRight   []int          `json:"surface_right"`
	SurfaceNames   map[int]string `json:"surface_names,omitempty"`
	Pairs          []Pair         `json:"pairs"`
}

type rect struct{ x0, y0, x1, y1 int }

func contains(r rect, x, y int) bool {
	return x >= r.x0 && x < r.x1 && y >= r.y0 && y < r.y1
}

func encodeNRGBA(im *image.NRGBA) ([]byte, error) {
	var b bytes.Buffer
	if err := png.Encode(&b, im); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

func hash2(x, y int) uint32 {
	h := uint32(uint64(x)*374761393 + uint64(y)*668265263 + 1442695041)
	h = (h ^ (h >> 13)) * 1274126177
	return h ^ (h >> 16)
}

func texturedBackground(qx, qy float64) color.NRGBA {
	ix, iy := int(math.Floor(qx)), int(math.Floor(qy))
	n := int(hash2(ix, iy)%25) - 12
	r, g, b := 43+n, 53+n, 66+n
	// Fine woven grid and diagonal texture keep the background recognizable
	// after the pillar/parallax composite and enlarged proof inspection.
	if ix%16 == 0 || iy%16 == 0 {
		r += 26
		g += 29
		b += 34
	}
	if (int(math.Floor(qx/5))+int(math.Floor(qy/5)))%2 == 0 {
		r += 5
		g += 7
		b += 9
	}
	if (hash2(ix+17, iy-11) % 19) == 0 {
		r += 18
		g += 20
		b += 22
	}
	return color.NRGBA{R: clampByte(r), G: clampByte(g), B: clampByte(b), A: 255}
}

func pillarColor(qx float64, y int, left bool) color.NRGBA {
	// Controlled calibration band at the exact edge probe row. The endpoint
	// colors deliberately differ so the requested ratio transition is exact
	// and auditable.
	if y >= 76 && y <= 83 {
		if y == 78 || y == 82 {
			return color.NRGBA{R: 24, G: 20, B: 28, A: 255}
		}
		if left {
			return color.NRGBA{R: 232, G: 92, B: 48, A: 255}
		}
		return color.NRGBA{R: 48, G: 128, B: 232, A: 255}
	}
	// Fluted neutral pillar surface, attached to the common surface coordinate.
	shade := 0
	if int(math.Floor(qx/3))%2 == 0 {
		shade = 16
	} else {
		shade = -10
	}
	edge := math.Abs((qx - 82.5) / 14.0)
	if edge > 0.72 {
		shade -= int(18 * (edge - 0.72) / 0.28)
	}
	v := 118 + shade + int(hash2(int(qx), y)%7)
	return color.NRGBA{R: clampByte(v + 4), G: clampByte(v + 7), B: clampByte(v + 12), A: 255}
}

func plaqueColor(x, y int) color.NRGBA {
	if y%10 < 2 {
		return color.NRGBA{R: 31, G: 55, B: 99, A: 255}
	}
	if x == 93 || x == 106 || y == 34 || y == 61 {
		return color.NRGBA{R: 255, G: 226, B: 138, A: 255}
	}
	return color.NRGBA{R: 244, G: 178, B: 48, A: 255}
}

func clampByte(v int) uint8 {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return uint8(v)
}

// DefaultOrder builds the mandated audit scene: a fractional pillar edge in
// one middle pixel, textured background, a left-only plaque strip, a true
// black patch, and a partially-pending gap immediately beside that black.
func DefaultOrder() (*Order, error) {
	const w, h = 240, 160
	o := &Order{
		Width: w, Height: h, Ratio: 0.5,
		Lens:      LensSpec{DPI: 600, LPI: 100, Slant: 7, Phase: 0.12, Offset: 0, Observer: 1},
		DepthLeft: make([]float64, w*h), DepthRight: make([]float64, w*h),
		DisparityLeft: make([]float64, w*h), DisparityRight: make([]float64, w*h),
		ValidLeft: make([]bool, w*h), ValidRight: make([]bool, w*h),
		SurfaceLeft: make([]int, w*h), SurfaceRight: make([]int, w*h),
		SurfaceNames: map[int]string{
			surfaceBackground: "textured_background",
			surfacePillar:     "pillar",
			surfacePlaque:     "left_only_plaque",
			surfaceBlack:      "true_black",
		},
	}

	pillarL := rect{64, 28, 92, 120}
	pillarR := rect{73, 28, 101, 120}
	plaqueL := rect{93, 34, 107, 62}
	plaqueR := rect{99, 34, 113, 62}
	blackL := rect{102, 72, 114, 100}
	blackR := rect{105, 72, 117, 100}
	gapL := rect{114, 72, 126, 100}
	gapR := rect{117, 72, 129, 100}

	left := image.NewNRGBA(image.Rect(0, 0, w, h))
	right := image.NewNRGBA(image.Rect(0, 0, w, h))

	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			i := y*w + x

			// Left endpoint classification and colors.
			switch {
			case contains(pillarL, x, y):
				o.ValidLeft[i] = true
				o.DepthLeft[i] = 4
				o.DisparityLeft[i] = 9
				o.SurfaceLeft[i] = surfacePillar
				q := float64(x) + 0.5 + o.Ratio*9
				left.SetNRGBA(x, y, pillarColor(q, y, true))
			case contains(plaqueL, x, y):
				o.ValidLeft[i] = true
				o.DepthLeft[i] = 6
				o.DisparityLeft[i] = 6
				o.SurfaceLeft[i] = surfacePlaque
				left.SetNRGBA(x, y, plaqueColor(x, y))
			case contains(blackL, x, y):
				o.ValidLeft[i] = true
				o.DepthLeft[i] = 12
				o.DisparityLeft[i] = 3
				o.SurfaceLeft[i] = surfaceBlack
				left.SetNRGBA(x, y, color.NRGBA{A: 255})
			default:
				o.ValidLeft[i] = true
				o.DepthLeft[i] = 12
				o.DisparityLeft[i] = 3
				o.SurfaceLeft[i] = surfaceBackground
				q := float64(x) + 0.5 + o.Ratio*3
				left.SetNRGBA(x, y, texturedBackground(q, float64(y)+0.5))
			}

			// Right endpoint classification. Pillar has priority over plaque.
			switch {
			case contains(pillarR, x, y):
				o.ValidRight[i] = true
				o.DepthRight[i] = 4
				o.DisparityRight[i] = -9
				o.SurfaceRight[i] = surfacePillar
				q := float64(x) + 0.5 - (1-o.Ratio)*9
				right.SetNRGBA(x, y, pillarColor(q, y, false))
			case contains(plaqueR, x, y):
				o.ValidRight[i] = true
				o.DepthRight[i] = 6
				o.DisparityRight[i] = -6
				o.SurfaceRight[i] = surfacePlaque
				right.SetNRGBA(x, y, plaqueColor(x, y))
			case contains(blackR, x, y):
				o.ValidRight[i] = true
				o.DepthRight[i] = 12
				o.DisparityRight[i] = -3
				o.SurfaceRight[i] = surfaceBlack
				right.SetNRGBA(x, y, color.NRGBA{A: 255})
			default:
				o.ValidRight[i] = true
				o.DepthRight[i] = 12
				o.DisparityRight[i] = -3
				o.SurfaceRight[i] = surfaceBackground
				q := float64(x) + 0.5 - (1-o.Ratio)*3
				right.SetNRGBA(x, y, texturedBackground(q, float64(y)+0.5))
			}
		}
	}

	// The work order has no confirmed depth/disparity inside the disocclusion
	// data gap. The original raster colors are still present, but the solver
	// must not treat them as a confirmed surface.
	for y := gapL.y0; y < gapL.y1; y++ {
		for x := gapL.x0; x < gapL.x1; x++ {
			i := y*w + x
			o.ValidLeft[i] = false
			o.DepthLeft[i] = 0
			o.DisparityLeft[i] = 0
			o.SurfaceLeft[i] = 0
		}
	}
	for y := gapR.y0; y < gapR.y1; y++ {
		for x := gapR.x0; x < gapR.x1; x++ {
			i := y*w + x
			o.ValidRight[i] = false
			o.DepthRight[i] = 0
			o.DisparityRight[i] = 0
			o.SurfaceRight[i] = 0
		}
	}

	// Mark every exact, same-surface correspondence. Occluded plaque pixels
	// deliberately have no pair.
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			i := y*w + x
			if !o.ValidLeft[i] || o.SurfaceLeft[i] == 0 {
				continue
			}
			d := math.Round(o.DisparityLeft[i])
			rx, ry := x+int(d), y
			if rx < 0 || rx >= w || ry < 0 || ry >= h {
				continue
			}
			ri := ry*w + rx
			if !o.ValidRight[ri] || o.SurfaceRight[ri] != o.SurfaceLeft[i] {
				continue
			}
			name := o.SurfaceNames[o.SurfaceLeft[i]]
			o.Pairs = append(o.Pairs, Pair{LX: x, LY: y, RX: rx, RY: ry, Surface: name})
		}
	}

	var err error
	if o.LeftPNG, err = encodeNRGBA(left); err != nil {
		return nil, err
	}
	if o.RightPNG, err = encodeNRGBA(right); err != nil {
		return nil, err
	}
	return o, nil
}
