package split

import (
	"bytes"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"sort"

	"local/lenticular-press/internal/lens"
)

type stripLayer struct {
	sheet *Sheet
	trim  *image.NRGBA
	x0    int
	x1    int
	z     int
}

func drawCrop(dst *image.NRGBA, src image.Image, sourcePoint image.Point) {
	draw.Draw(dst, dst.Bounds(), src, sourcePoint, draw.Src)
}

// Assemble rebuilds the physical paper layer from the encoded split PNG files.
// It decodes those files again so verification uses the actual print pixels
// delivered to the printer, not the in-memory source crop.
func Assemble(plan *Plan, placements []Placement, cfg Geometry) (*PlacementResult, error) {
	if plan == nil {
		return nil, fmt.Errorf("缺少分幅计划")
	}
	w, h := plan.FullWidth, plan.FullHeight
	offsetBySheet := map[string]int{}
	for _, p := range placements {
		offsetBySheet[p.SheetID] = p.OffsetX
	}

	layers := make([]stripLayer, 0, len(plan.Sheets))
	for i := range plan.Sheets {
		s := &plan.Sheets[i]
		if len(s.PNG) == 0 {
			return nil, fmt.Errorf("印片 %s 缺少分幅 PNG 像素", s.ID)
		}
		decoded, err := png.Decode(bytes.NewReader(s.PNG))
		if err != nil {
			return nil, fmt.Errorf("印片 %s 无法复验：%w", s.ID, err)
		}
		trim := image.NewNRGBA(image.Rect(0, 0, s.BodyWidth, h))
		draw.Draw(trim, trim.Bounds(), decoded, image.Point{X: s.LeftCutLocal, Y: 0}, draw.Src)
		offset := offsetBySheet[s.ID]
		x0 := s.BodyX + offset
		layers = append(layers, stripLayer{sheet: s, trim: trim, x0: x0, x1: x0 + s.BodyWidth, z: s.Z})
	}

	// Work-order stack order runs from back (small Z) to front (large Z).
	sort.SliceStable(layers, func(i, j int) bool { return layers[i].z < layers[j].z })
	canvas := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.Draw(canvas, canvas.Bounds(), image.NewUniform(paperColor(plan.PaperRGB)), image.Point{}, draw.Src)
	for _, layer := range layers {
		destination := image.Rect(layer.x0, 0, layer.x1, h)
		visible := destination.Intersect(canvas.Bounds())
		if visible.Empty() {
			continue
		}
		sourcePoint := image.Point{X: visible.Min.X - layer.x0, Y: visible.Min.Y}
		draw.Draw(canvas, visible, layer.trim, sourcePoint, draw.Src)
	}

	result := &PlacementResult{Placements: append([]Placement(nil), placements...)}
	pitch := pitchPixels(cfg)
	for _, s := range plan.Sheets {
		offset := offsetBySheet[s.ID]
		placedX := s.BodyX + offset
		result.SheetPhases = append(result.SheetPhases, SheetPlacementPhase{
			SheetID:               s.ID,
			OffsetX:               offset,
			NominalPlacementX:     s.BodyX,
			PlacedX:               placedX,
			PhaseShiftPeriods:     float64(offset) / pitch,
			LensPhaseAtPlacedLeft: cfg.Phase + float64(placedX)/pitch,
			SourceBodyPhase:       s.BodyLeftPhase,
		})
	}
	result.Gaps = findGaps(w, layers, plan.BaseColor)
	result.Overlaps = findOverlaps(w, layers)

	assemblyPNG, err := lens.EncodePNG(canvas)
	if err != nil {
		return nil, err
	}
	result.AssemblyPNG = lens.WithPhysicalDPI(assemblyPNG, cfg.DPI)

	proof, _, err := lens.ObservePrint(canvas, lens.ObservationConfig{
		DPI:      cfg.DPI,
		LPI:      cfg.LPI,
		Slant:    cfg.Slant,
		Phase:    cfg.Phase,
		Offset:   cfg.Offset,
		Observer: cfg.Observer,
		Views:    cfg.Views,
	})
	if err != nil {
		return nil, err
	}
	proofPNG, err := lens.EncodePNG(proof)
	if err != nil {
		return nil, err
	}
	result.ProofPNG = lens.WithPhysicalDPI(proofPNG, cfg.DPI)
	return result, nil
}

type interval struct {
	id string
	x0 int
	x1 int
	z  int
}

func findGaps(w int, layers []stripLayer, baseColor string) []GapRect {
	intervals := make([]interval, 0, len(layers))
	for _, layer := range layers {
		x0 := maxInt(0, layer.x0)
		x1 := minInt(w, layer.x1)
		if x1 > x0 {
			intervals = append(intervals, interval{id: layer.sheet.ID, x0: x0, x1: x1, z: layer.z})
		}
	}
	sort.Slice(intervals, func(i, j int) bool { return intervals[i].x0 < intervals[j].x0 })
	var gaps []GapRect
	cursor := 0
	for _, in := range intervals {
		if in.x0 > cursor {
			gaps = append(gaps, GapRect{X: cursor, Width: in.x0 - cursor, Color: baseColor})
		}
		if in.x1 > cursor {
			cursor = in.x1
		}
	}
	if cursor < w {
		gaps = append(gaps, GapRect{X: cursor, Width: w - cursor, Color: baseColor})
	}
	return gaps
}

func findOverlaps(w int, layers []stripLayer) []OverlapRect {
	var overlaps []OverlapRect
	for i := 0; i < len(layers); i++ {
		for j := i + 1; j < len(layers); j++ {
			a, b := layers[i], layers[j]
			lo := maxInt(maxInt(a.x0, b.x0), 0)
			hi := minInt(minInt(a.x1, b.x1), w)
			if hi <= lo {
				continue
			}
			lower, top := a, b
			if lower.z > top.z {
				lower, top = top, lower
			}
			overlaps = append(overlaps, OverlapRect{
				X:            lo,
				Width:        hi - lo,
				LowerSheetID: lower.sheet.ID,
				TopSheetID:   top.sheet.ID,
				TopZ:         top.z,
			})
		}
	}
	sort.Slice(overlaps, func(i, j int) bool {
		if overlaps[i].X != overlaps[j].X {
			return overlaps[i].X < overlaps[j].X
		}
		return overlaps[i].Width > overlaps[j].Width
	})
	return overlaps
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
