package split

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"image/draw"

	"local/lenticular-press/internal/lens"
)

const (
	DemoWidth         = 360
	DemoHeight        = 96
	DemoDPI           = 600.0
	DemoLPI           = 97.0 // deliberately non-integer pixels per lens period
	DemoPhase         = 0.0
	DemoBleed         = 7
	DemoMaxSheetW     = 150
	DemoPaperColor    = "#F2E8D5"
	DemoGapOffset     = 2
	DemoOverlapOffset = -2
)

// DemoCandidates is the deterministic left-to-right candidate sequence used
// by the required verification scenario.
var DemoCandidates = []Candidate{
	{ID: "C0", X: 96, Tolerance: 1},  // robust winner start
	{ID: "C1", X: 98, Tolerance: 1},  // upper endpoint 99 just crosses edge 16P
	{ID: "C2", X: 100, Tolerance: 1}, // lower endpoint 99 is only 0.0309 px inside
	{ID: "C3", X: 144, Tolerance: 1}, // body fits 150, but 144+7 bleed = 151
	{ID: "C4", X: 232, Tolerance: 1}, // robust winner right seam
	{ID: "C5", X: 233, Tolerance: 1}, // pair with C0 gives 151 px middle file
	{ID: "C6", X: 238, Tolerance: 1},
}

// DemoViews builds four opaque color-and-number views. The large digit is a
// 5x7 bitmap scaled by 10 so the reconstructed observer proof is inspectable.
func DemoViews() []lens.View {
	palette := []color.NRGBA{
		{R: 214, G: 69, B: 69, A: 255},  // 1 red
		{R: 47, G: 158, B: 68, A: 255},  // 2 green
		{R: 43, G: 108, B: 176, A: 255}, // 3 blue
	}
	font := map[int][]string{
		1: {"00100", "01100", "00100", "00100", "00100", "00100", "01110"},
		2: {"01110", "10001", "00001", "00010", "00100", "01000", "11111"},
		3: {"11110", "00001", "00001", "01110", "00001", "00001", "11110"},
		4: {"00010", "00110", "01010", "10010", "11111", "00010", "00010"},
	}
	views := make([]lens.View, 0, 4)
	for i, ink := range palette {
		img := image.NewNRGBA(image.Rect(0, 0, DemoWidth, DemoHeight))
		draw.Draw(img, img.Bounds(), image.NewUniform(ink), image.Point{}, draw.Src)
		// A quiet border keeps the color field identifiable in a contact sheet.
		border := color.NRGBA{R: 255, G: 248, B: 230, A: 255}
		for x := 0; x < DemoWidth; x++ {
			img.SetNRGBA(x, 0, border)
			img.SetNRGBA(x, DemoHeight-1, border)
		}
		for y := 0; y < DemoHeight; y++ {
			img.SetNRGBA(0, y, border)
			img.SetNRGBA(DemoWidth-1, y, border)
		}
		digit := i + 1
		scale := 10
		x0 := (DemoWidth - 5*scale) / 2
		y0 := (DemoHeight - 7*scale) / 2
		shadow := color.NRGBA{R: 24, G: 28, B: 32, A: 255}
		drawDigit(img, font[digit], x0+4, y0+4, scale, shadow)
		drawDigit(img, font[digit], x0, y0, scale, border)
		data, err := lens.EncodePNG(img)
		if err != nil {
			panic(err)
		}
		views = append(views, lens.View{Name: fmt.Sprintf("颜色编号视图 %d", digit), PNG: data})
	}
	return views
}

func drawDigit(img *image.NRGBA, glyph []string, x0, y0, scale int, c color.Color) {
	for row, line := range glyph {
		for col, ch := range line {
			if ch != '1' {
				continue
			}
			rect := image.Rect(
				x0+col*scale, y0+row*scale,
				x0+(col+1)*scale, y0+(row+1)*scale,
			)
			draw.Draw(img, rect, image.NewUniform(c), image.Point{}, draw.Src)
		}
	}
}

// DemoRequest generates the complete woven wide original with the existing
// analytical lenticular workflow and returns the split work-order request.
func DemoRequest() Request {
	views := DemoViews()
	woven, err := lens.Process(context.Background(), lens.Input{
		Views:    views,
		DPI:      DemoDPI,
		LPI:      DemoLPI,
		Slant:    0,
		Phase:    DemoPhase,
		Offset:   0,
		Observer: 0,
	})
	if err != nil {
		panic(err)
	}
	return Request{
		Image: woven.Print,
		Lens: Geometry{
			DPI: DemoDPI, LPI: DemoLPI, Slant: 0, Phase: DemoPhase,
			Offset: 0, Views: len(views), Observer: 0,
		},
		MaxSheetWidth: DemoMaxSheetW,
		Bleed:         DemoBleed,
		Candidates:    append([]Candidate(nil), DemoCandidates...),
		BaseColor:     DemoPaperColor,
		StackOrder:    []string{"sheet-1", "sheet-2", "sheet-3"},
	}
}

// DemoRun contains the nominal plan and the two required actual-mount records.
type DemoRun struct {
	Views   []lens.View
	Base    Request
	Nominal Report
	Gap     Report
	Overlap Report
}

// RunDemo executes all deterministic scenarios and validates the required edge
// cases. It does not write files.
func RunDemo(ctx context.Context) (*DemoRun, error) {
	base := DemoRequest()
	nominal, err := Process(ctx, base)
	if err != nil {
		return nil, fmt.Errorf("nominal split: %w", err)
	}
	gapReq := base
	gapReq.Placements = []Placement{{SheetID: "sheet-3", OffsetX: DemoGapOffset}}
	gap, err := Process(ctx, gapReq)
	if err != nil {
		return nil, fmt.Errorf("gap placement: %w", err)
	}
	overlapReq := base
	overlapReq.Placements = []Placement{{SheetID: "sheet-3", OffsetX: DemoOverlapOffset}}
	overlap, err := Process(ctx, overlapReq)
	if err != nil {
		return nil, fmt.Errorf("overlap placement: %w", err)
	}
	run := &DemoRun{Views: DemoViews(), Base: base, Nominal: nominal, Gap: gap, Overlap: overlap}
	if err := AssertDemoRun(run); err != nil {
		return nil, err
	}
	return run, nil
}
