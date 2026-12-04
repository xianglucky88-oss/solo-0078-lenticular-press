package split

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"

	"local/lenticular-press/internal/lens"
)

var (
	errImageSizeMismatch   = errors.New("整幅原图解码尺寸与 PNG 配置不一致")
	errTransparentOriginal = errors.New("整幅原图必须完全不透明")
)

// Process validates a split request, chooses the cut set, renders every print
// file from the same full-original coordinates, and builds the actual-mount
// assembly plus whole-lens observation proof.
func Process(ctx context.Context, req Request) (Report, error) {
	w, h, err := ValidateRequest(req)
	if err != nil {
		return Report{}, err
	}
	if err := ctx.Err(); err != nil {
		return Report{}, err
	}
	full, err := png.Decode(bytes.NewReader(req.Image))
	if err != nil {
		return Report{}, err
	}
	if full.Bounds().Dx() != w || full.Bounds().Dy() != h {
		return Report{}, errImageSizeMismatch
	}
	if opaque, ok := full.(interface{ Opaque() bool }); !ok || !opaque.Opaque() {
		return Report{}, errTransparentOriginal
	}

	plan, err := BuildPlan(w, h, req)
	if err != nil {
		return Report{}, err
	}
	if err := renderSheetPNGs(full, plan, req.Lens.DPI); err != nil {
		return Report{}, err
	}
	if err := ctx.Err(); err != nil {
		return Report{}, err
	}
	assembly, err := Assemble(plan, req.Placements, req.Lens)
	if err != nil {
		return Report{}, err
	}
	return Report{Plan: *plan, Assembly: *assembly}, nil
}

func renderSheetPNGs(full image.Image, plan *Plan, dpi float64) error {
	bounds := full.Bounds()
	for i := range plan.Sheets {
		sheet := &plan.Sheets[i]
		img := image.NewNRGBA(image.Rect(0, 0, sheet.SourceWidth, plan.FullHeight))
		drawCrop(img, full, image.Point{X: sheet.SourceX, Y: bounds.Min.Y})
		data, err := lens.EncodePNG(img)
		if err != nil {
			return err
		}
		sheet.PNG = lens.WithPhysicalDPI(data, dpi)
	}
	return nil
}
