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
	for y := 0; y < height; y++ {
		if e := ctx.Err(); e != nil {
			return Report{}, e
		}
		for x := 0; x < width; x++ {
			row[x] = weave(views, grid, x, y)
			window[x] = coverage(grid, x, y, input.Offset)[input.Observer]
			measured.record(row[x], window[x])
			bitmap.SetNRGBA(x, y, colorOf(row[x].color))
		}
		proofRow(proof, aperture, y, row, window, radius)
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
	return out, nil
}
