package middle

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
)

type Coverage struct {
	X         int                `json:"x"`
	Y         int                `json:"y"`
	Both      float64            `json:"both_confirmed"`
	LeftOnly  float64            `json:"left_only"`
	RightOnly float64            `json:"right_only"`
	Pending   float64            `json:"pending_gap"`
	Surfaces  map[string]float64 `json:"surface_area,omitempty"`
}

type Result struct {
	Middle      *image.NRGBA
	DetailProof *image.NRGBA
	PendingMask *image.Gray
	Coverage    []Coverage
}

type candidate struct {
	depth   float64
	r       uint8
	g       uint8
	b       uint8
	surface int32
	pair    int32
}

const (
	catBoth = iota
	catLeft
	catRight
	catPending
)

var linearByte [256]float64

func init() {
	for i := range linearByte {
		v := float64(i) / 255
		if v <= 0.04045 {
			linearByte[i] = v / 12.92
		} else {
			linearByte[i] = math.Pow((v+0.055)/1.055, 2.4)
		}
	}
}

func linearToSRGB(v float64) uint8 {
	v = math.Max(0, math.Min(1, v))
	if v <= 0.0031308 {
		return uint8(math.Round(255 * 12.92 * v))
	}
	return uint8(math.Round(255 * (1.055*math.Pow(v, 1/2.4) - 0.055)))
}

func colorFromLinear(c [3]float64) color.NRGBA {
	return color.NRGBA{R: linearToSRGB(c[0]), G: linearToSRGB(c[1]), B: linearToSRGB(c[2]), A: 255}
}

func candidateLinear(c candidate) [3]float64 {
	return [3]float64{linearByte[c.r], linearByte[c.g], linearByte[c.b]}
}

func decodeNRGBA(data []byte) (*image.NRGBA, error) {
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	b := img.Bounds()
	dst := image.NewNRGBA(b)
	draw.Draw(dst, b, img, b.Min, draw.Src)
	return dst, nil
}

// Synthesize renders the ratio view with equal-area subpixel coverage.
// Endpoint pixel tiles are translated by the ratio-scaled signed disparity;
// depth resolves overlap, and explicit pair IDs decide whether both endpoints
// prove the same foremost surface.
func Synthesize(o *Order) (*Result, error) {
	if o.Width <= 0 || o.Height <= 0 {
		return nil, fmtError("work order has invalid dimensions")
	}
	if o.Ratio < 0 || o.Ratio > 1 {
		return nil, fmtError("middle-view ratio must be between 0 and 1")
	}
	n := o.Width * o.Height
	if len(o.DepthLeft) != n || len(o.DepthRight) != n ||
		len(o.DisparityLeft) != n || len(o.DisparityRight) != n ||
		len(o.ValidLeft) != n || len(o.ValidRight) != n ||
		len(o.SurfaceLeft) != n || len(o.SurfaceRight) != n {
		return nil, fmtError("depth/disparity/validity arrays must match image dimensions")
	}
	left, err := decodeNRGBA(o.LeftPNG)
	if err != nil {
		return nil, fmtError("decode left PNG: %w", err)
	}
	right, err := decodeNRGBA(o.RightPNG)
	if err != nil {
		return nil, fmtError("decode right PNG: %w", err)
	}
	if left.Bounds().Dx() != o.Width || left.Bounds().Dy() != o.Height ||
		right.Bounds().Dx() != o.Width || right.Bounds().Dy() != o.Height {
		return nil, fmtError("PNG dimensions do not match work order")
	}

	pairL := make([]int32, n)
	pairR := make([]int32, n)
	for i := range pairL {
		pairL[i] = -1
		pairR[i] = -1
	}
	for id, p := range o.Pairs {
		if p.LX < 0 || p.LX >= o.Width || p.LY < 0 || p.LY >= o.Height ||
			p.RX < 0 || p.RX >= o.Width || p.RY < 0 || p.RY >= o.Height {
			continue
		}
		pairL[p.LY*o.Width+p.LX] = int32(id)
		pairR[p.RY*o.Width+p.RX] = int32(id)
	}

	k := Subsamples
	hw, hh := o.Width*k, o.Height*k
	hn := hw * hh
	bufL := make([]candidate, hn)
	bufR := make([]candidate, hn)
	for i := range bufL {
		bufL[i].depth = math.Inf(1)
		bufL[i].pair = -1
		bufR[i].depth = math.Inf(1)
		bufR[i].pair = -1
	}

	renderSide(bufL, left, o, true, pairL)
	renderSide(bufR, right, o, false, pairR)

	middle := image.NewNRGBA(image.Rect(0, 0, o.Width, o.Height))
	detail := image.NewNRGBA(image.Rect(0, 0, hw, hh))
	mask := image.NewGray(image.Rect(0, 0, o.Width, o.Height))
	coverage := make([]Coverage, n)
	sumR := make([]float64, n)
	sumG := make([]float64, n)
	sumB := make([]float64, n)
	counts := make([][4]int, n)
	surfaceSamples := make([]map[int]int, n)
	marker := [3]float64{linearByte[255], linearByte[0], linearByte[255]}
	const depthEps = 1e-9

	for hy := 0; hy < hh; hy++ {
		for hx := 0; hx < hw; hx++ {
			hi := hy*hw + hx
			x, y := hx/k, hy/k
			idx := y*o.Width + x
			l, r := bufL[hi], bufR[hi]
			var c [3]float64
			kind := catPending
			surfaceID := 0

			lOK := !math.IsInf(l.depth, 1)
			rOK := !math.IsInf(r.depth, 1)
			switch {
			case lOK && rOK:
				switch {
				case l.pair >= 0 && l.pair == r.pair:
					kind = catBoth
					surfaceID = int(l.surface)
					cl, cr := candidateLinear(l), candidateLinear(r)
					c[0] = (1-o.Ratio)*cl[0] + o.Ratio*cr[0]
					c[1] = (1-o.Ratio)*cl[1] + o.Ratio*cr[1]
					c[2] = (1-o.Ratio)*cl[2] + o.Ratio*cr[2]
				case l.depth < r.depth-depthEps:
					kind = catLeft
					surfaceID = int(l.surface)
					c = candidateLinear(l)
				case r.depth < l.depth-depthEps:
					kind = catRight
					surfaceID = int(r.surface)
					c = candidateLinear(r)
				default:
					// Equal-depth candidates without an explicit common pair
					// cannot be certified as the same surface.
					kind = catPending
					c = marker
				}
			case lOK:
				kind = catLeft
				surfaceID = int(l.surface)
				c = candidateLinear(l)
			case rOK:
				kind = catRight
				surfaceID = int(r.surface)
				c = candidateLinear(r)
			default:
				c = marker
			}

			if kind == catPending {
				c = marker
				// High-resolution audit proof uses a non-black hatch. The
				// pattern is evaluated at subpixel resolution, so even a
				// partial gap retains a visible marker inside the proof.
				if (hx+hy)%12 < 3 {
					detail.SetNRGBA(hx, hy, color.NRGBA{R: 255, G: 224, B: 0, A: 255})
				} else {
					detail.SetNRGBA(hx, hy, color.NRGBA{R: 255, G: 45, B: 205, A: 255})
				}
			} else {
				dc := colorFromLinear(c)
				detail.SetNRGBA(hx, hy, dc)
			}

			sumR[idx] += c[0]
			sumG[idx] += c[1]
			sumB[idx] += c[2]
			counts[idx][kind]++
			if surfaceID != 0 {
				if surfaceSamples[idx] == nil {
					surfaceSamples[idx] = make(map[int]int)
				}
				surfaceSamples[idx][surfaceID]++
			}
		}
	}

	samples := float64(k * k)
	for y := 0; y < o.Height; y++ {
		for x := 0; x < o.Width; x++ {
			idx := y*o.Width + x
			avg := [3]float64{sumR[idx] / samples, sumG[idx] / samples, sumB[idx] / samples}
			middle.SetNRGBA(x, y, colorFromLinear(avg))
			cov := Coverage{
				X: x, Y: y,
				Both:      float64(counts[idx][catBoth]) / samples,
				LeftOnly:  float64(counts[idx][catLeft]) / samples,
				RightOnly: float64(counts[idx][catRight]) / samples,
				Pending:   float64(counts[idx][catPending]) / samples,
			}
			if len(surfaceSamples[idx]) > 0 {
				cov.Surfaces = make(map[string]float64, len(surfaceSamples[idx]))
				for id, cnt := range surfaceSamples[idx] {
					name := o.SurfaceNames[id]
					if name == "" {
						name = "surface" + string(rune('0'+id))
					}
					cov.Surfaces[name] = float64(cnt) / samples
				}
			}
			coverage[idx] = cov
			mask.SetGray(x, y, color.Gray{Y: uint8(math.Round(255 * cov.Pending))})
		}
	}

	return &Result{Middle: middle, DetailProof: detail, PendingMask: mask, Coverage: coverage}, nil
}

func renderSide(buf []candidate, img *image.NRGBA, o *Order, leftSide bool, pairID []int32) {
	k := Subsamples
	hw := o.Width * k
	hh := o.Height * k
	for y := 0; y < o.Height; y++ {
		for x := 0; x < o.Width; x++ {
			idx := y*o.Width + x
			var valid bool
			var depth, disparity float64
			var surface int
			if leftSide {
				valid = o.ValidLeft[idx]
				depth = o.DepthLeft[idx]
				disparity = o.DisparityLeft[idx]
				surface = o.SurfaceLeft[idx]
			} else {
				valid = o.ValidRight[idx]
				depth = o.DepthRight[idx]
				disparity = o.DisparityRight[idx]
				surface = o.SurfaceRight[idx]
			}
			if !valid {
				continue
			}

			var x0 float64
			if leftSide {
				// M = L + ratio * (R-L), and DisparityLeft is R-L.
				x0 = float64(x) + o.Ratio*disparity
			} else {
				// DisparityRight is L-R. Starting at R and moving toward L by
				// the remaining fraction reaches the same ratio viewpoint.
				x0 = float64(x) + (1-o.Ratio)*disparity
			}
			x1 := x0 + 1

			hxLo := int(math.Floor(x0*float64(k))) - 1
			hxHi := int(math.Ceil(x1*float64(k))) + 1
			if hxLo < 0 {
				hxLo = 0
			}
			if hxHi > hw-1 {
				hxHi = hw - 1
			}
			vyLo, vyHi := y*k, (y+1)*k
			if vyHi > hh {
				vyHi = hh
			}

			pi := img.PixOffset(x, y)
			r, g, b := img.Pix[pi], img.Pix[pi+1], img.Pix[pi+2]
			pid := pairID[idx]
			sid := int32(surface)
			z := depth

			for vy := vyLo; vy < vyHi; vy++ {
				cy := (float64(vy) + 0.5) / float64(k)
				if cy < float64(y) || cy >= float64(y+1) {
					continue
				}
				rowBase := vy * hw
				for hx := hxLo; hx <= hxHi; hx++ {
					cx := (float64(hx) + 0.5) / float64(k)
					if cx < x0 || cx >= x1 {
						continue
					}
					hi := rowBase + hx
					if z < buf[hi].depth {
						buf[hi] = candidate{depth: z, r: r, g: g, b: b, surface: sid, pair: pid}
					}
				}
			}
		}
	}
}

func encodePNG(img image.Image) ([]byte, error) {
	var b bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := enc.Encode(&b, img); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

func fmtError(format string, args ...any) error {
	return fmt.Errorf(format, args...)
}
