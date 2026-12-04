package split

import (
	"fmt"
	"math"
)

const columnEpsilon = 1e-9

func pitchPixels(g Geometry) float64 {
	return g.DPI / g.LPI
}

// boundary returns the whole-paper x coordinate of lens-column boundary k.
// Column k is the half-open interval [boundary(k), boundary(k+1)).
func boundary(k int, phase, pitch float64) float64 {
	return (float64(k) - phase) * pitch
}

func columnAt(x int, phase, pitch float64) int {
	phaseCoordinate := phase + float64(x)/pitch
	return int(math.Floor(phaseCoordinate + columnEpsilon))
}

// seamCheck classifies a nominal cut and its two tolerance endpoints against
// the continuous non-integer-pitch vertical lens columns.
func seamCheck(c Candidate, w, bleed int, g Geometry) CandidateReport {
	pitch := pitchPixels(g)
	nominalColumn := columnAt(c.X, g.Phase, pitch)
	column := Column{
		Index: nominalColumn,
		Left:  boundary(nominalColumn, g.Phase, pitch),
		Right: boundary(nominalColumn+1, g.Phase, pitch),
		Pitch: pitch,
		Phase: g.Phase,
	}
	lowX := c.X - c.Tolerance
	highX := c.X + c.Tolerance
	lowColumn := columnAt(lowX, g.Phase, pitch)
	highColumn := columnAt(highX, g.Phase, pitch)
	valid := lowColumn == nominalColumn && highColumn == nominalColumn &&
		float64(lowX) >= column.Left-columnEpsilon &&
		float64(highX) <= column.Right+columnEpsilon

	report := CandidateReport{
		ID:              c.ID,
		X:               c.X,
		Tolerance:       c.Tolerance,
		SeamValid:       valid,
		Column:          &column,
		ToleranceLow:    lowX,
		ToleranceHigh:   highX,
		LowColumn:       lowColumn,
		HighColumn:      highColumn,
		FirstSheetWidth: c.X + bleed,
		LastSheetWidth:  w - c.X + bleed,
	}
	if !valid {
		if highColumn > nominalColumn {
			edge := boundary(nominalColumn+1, g.Phase, pitch)
			crossed := edge
			report.CrossedBoundary = &crossed
			report.CrossingBy = float64(highX) - edge
			report.Reason = fmtCross("上公差端点", highX, edge, report.CrossingBy)
		} else if lowColumn < nominalColumn {
			edge := boundary(nominalColumn, g.Phase, pitch)
			crossed := edge
			report.CrossedBoundary = &crossed
			report.CrossingBy = edge - float64(lowX)
			report.Reason = fmtCross("下公差端点", lowX, edge, report.CrossingBy)
		} else {
			report.Reason = "公差端点未落在名义裁缝所属的同一条完整柱镜内"
		}
	}
	return report
}

func fmtCross(endpoint string, x int, edge, by float64) string {
	return fmt.Sprintf("%s x=%d 越过柱边 %.6f（柱边 x=%.6f，越界 %.6f 像素）", endpoint, x, edge, edge, by)
}
