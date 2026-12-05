package lens

import (
	"context"
	"image"
	"math"
)

func Process(ctx context.Context, input Input) (Report, error) {
	if e := validate(input); e != nil {
		return Report{}, e
	}
	views, e := readImages(input.Views)
	if e != nil {
		return Report{}, e
	}
	b := views[0].Bounds()
	grid := physical(input)
	bitmap, proof, aperture := image.NewNRGBA(b), image.NewNRGBA(b), image.NewNRGBA(b)
	width, height := b.Dx(), b.Dy()
	row, window := make([]pixel, width), make([]float64, width)
	var measured totals
	radius := int(math.Ceil(.5 / grid.ax))
	// 同一印样的另一张装带划痕的柱镜：印样不变，只改变观察结果。
	var prep *prepared
	if input.Scratches != nil && len(input.Scratches.Items) > 0 {
		prep = prepareScratches(input.Scratches, input.DPI, height)
	}
	var sTotals scratchTotals
	var sProof, sRemain *image.NRGBA
	var effMid []float64
	var unmFlags []bool
	if prep != nil {
		sProof, sRemain = image.NewNRGBA(b), image.NewNRGBA(b)
		effMid = make([]float64, width)
		unmFlags = make([]bool, width)
	}
	for y := 0; y < height; y++ {
		if e := ctx.Err(); e != nil {
			return Report{}, e
		}
		for x := 0; x < width; x++ {
			row[x] = weave(views, grid, x, y)
			window[x] = coverage(grid, x, y, input.Offset)[input.Observer]
			measured.record(row[x], window[x])
			bitmap.SetNRGBA(x, y, colorOf(row[x].color))
			if prep != nil {
				lo, mid, hi, unm := prep.attenuate(grid, x, y, input.Offset, input.Observer, window[x])
				effMid[x], unmFlags[x] = mid, unm
				sTotals.record(row[x], lo, hi, unm)
			}
		}
		proofRow(proof, aperture, y, row, window, radius)
		if prep != nil {
			scratchedProofRow(sProof, y, row, effMid, window, radius)
			remainingRow(sRemain, y, effMid, unmFlags)
		}
	}
	out := Report{Width: width, Height: height, Pitch: grid.pitch, Observer: input.Observer, Offset: input.Offset, Slant: input.Slant, Phase: input.Phase, DPI: input.DPI, LPI: input.LPI,
		Metrics: measured.metrics(input.Views, width*height, input.Observer)}
	if out.Print, e = encode(bitmap); e != nil {
		return Report{}, e
	}
	out.Print = physicalPrint(out.Print, input.DPI)
	if out.Proof, e = encode(proof); e != nil {
		return Report{}, e
	}
	if out.Aperture, e = encode(aperture); e != nil {
		return Report{}, e
	}
	if prep != nil {
		scratch := ScratchReport{Metrics: sTotals.metrics(input.Views, width*height, input.Observer, measured.aperture)}
		if scratch.Proof, e = encode(sProof); e != nil {
			return Report{}, e
		}
		if scratch.Remaining, e = encode(sRemain); e != nil {
			return Report{}, e
		}
		out.Scratch = &scratch
	}
	return out, nil
}
