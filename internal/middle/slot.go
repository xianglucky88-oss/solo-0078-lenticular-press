package middle

import (
	"image"
	"image/color"
	"math"
)

// renderSubpixelPrint is a slot-level audit of the unchanged physical lens
// geometry. Each 1/K subcell is assigned to the view whose slanted lens slot
// contains its center; unlike the area-integrated exported PNG, this makes a
// slot occupying part of a source pixel show the exact source color in that
// sub-area.
func renderSubpixelPrint(o *Order, middle *image.NRGBA) (*image.NRGBA, error) {
	left, err := decodeNRGBA(o.LeftPNG)
	if err != nil {
		return nil, err
	}
	right, err := decodeNRGBA(o.RightPNG)
	if err != nil {
		return nil, err
	}

	k := Subsamples
	w, h := o.Width, o.Height
	dst := image.NewNRGBA(image.Rect(0, 0, w*k, h*k))

	pitch := o.Lens.DPI / o.Lens.LPI
	radians := o.Lens.Slant * math.Pi / 180
	ax := math.Cos(radians) / pitch
	ay := -math.Sin(radians) / pitch
	viewCount := 3
	views := []*image.NRGBA{left, middle, right}

	for hy := 0; hy < h*k; hy++ {
		cy := (float64(hy) + 0.5) / float64(k)
		sy := int(math.Floor(cy))
		for hx := 0; hx < w*k; hx++ {
			cx := (float64(hx) + 0.5) / float64(k)
			sx := int(math.Floor(cx))

			q := o.Lens.Phase + cx*ax + cy*ay + o.Lens.Offset
			strip := int(math.Floor(q * float64(viewCount)))
			view := ((strip % viewCount) + viewCount) % viewCount

			c := views[view].NRGBAAt(sx, sy)
			dst.SetNRGBA(hx, hy, color.NRGBA{R: c.R, G: c.G, B: c.B, A: 255})
		}
	}
	return dst, nil
}
