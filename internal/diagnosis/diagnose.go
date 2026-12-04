package diagnosis

import (
	"math"
	"slices"
)

// Diagnose 用全部定位尺与相位实测共同推断平直竖柱的打印缩放、实体柱距与初始偏移。
func Diagnose(in Input) (Report, error) {
	if e := validate(in); e != nil {
		return Report{}, e
	}
	z := solver{
		in:             in,
		nominalPitchMM: mmPerInch / in.DPI * (in.DPI / in.LPI), // 每柱名义像素数 × 每像素毫米数
		nominalLensMM:  mmPerInch / in.LPI,
	}
	report := Report{
		SlantOnly:      true,
		NominalPitchMM: z.nominalPitchMM,
		NominalLensMM:  z.nominalLensMM,
		Ruler:          z.rulerRows(1),
		Categories:     []Category{},
		ReuseOriginal:  in.ReuseSheet,
	}

	scaleRange := z.rulerScaleInterval()
	if scaleRange.hi < scaleRange.lo {
		// 定位尺本身已无任何比例可解释。
		report.Verdict, report.VerdictLabel = "evidence_conflict", "证据冲突"
		report.Categories = []Category{}
		return report, nil
	}
	report.ScaleFeasible = &Range1D{Min: scaleRange.lo, Max: scaleRange.hi}

	found := map[string]Params{}
	pitchLo, pitchHi := in.PitchMM.SearchMax, in.PitchMM.SearchMin
	pitchFound := false
	for _, code := range []string{"both_pass", "adjust_print", "replace_lens", "adjust_both"} {
		for _, rect := range categoryRects(in, code, scaleRange) {
			if s, P, phi, ok := z.probe(rect.s, rect.p); ok {
				if _, seen := found[code]; !seen {
					found[code] = z.buildParams(s, P, phi)
				}
				pitchLo, pitchHi = min(pitchLo, P), max(pitchHi, P)
				pitchFound = true
			}
		}
	}
	// 在完整 s 可行区间上扫一遍，收紧实体柱距的推断包络。
	for _, P := range z.pitchEnvelope(scaleRange) {
		pitchLo, pitchHi = min(pitchLo, P.lo), max(pitchHi, P.hi)
		pitchFound = true
	}
	if !pitchFound {
		report.PitchFeasible = nil
	} else {
		report.PitchFeasible = &Range1D{Min: pitchLo, Max: pitchHi}
	}

	for _, code := range []string{"both_pass", "adjust_print", "replace_lens", "adjust_both"} {
		if params, ok := found[code]; ok {
			sPass := code == "both_pass" || code == "adjust_print"
			pPass := code == "both_pass" || code == "replace_lens"
			report.Categories = append(report.Categories, Category{
				Code: code, Name: categoryNames[code], ScalePass: sPass, PitchPass: pPass, Params: params,
			})
		}
	}

	switch len(report.Categories) {
	case 0:
		report.Verdict, report.VerdictLabel = "evidence_conflict", "证据冲突"
	case 1:
		code := report.Categories[0].Code
		report.Verdict = code
		report.VerdictLabel = categoryNames[code]
	default:
		report.Verdict, report.VerdictLabel = "inconclusive", "待查"
	}
	return report, nil
}

// rect 是 (s, P) 平面上的一个搜索矩形。
type rect struct{ s, p interval }

// categoryRects 给出某纠偏类别对应的全部搜索矩形，已与搜索域和定位尺 s 区间相交。
// 挖掉合格带时可能在合格带两侧各留一段，因此返回多个矩形。
func categoryRects(in Input, code string, scaleRange interval) []rect {
	sBand := interval{lo: in.Scale.SearchMin, hi: in.Scale.SearchMax}
	pBand := interval{lo: in.PitchMM.SearchMin, hi: in.PitchMM.SearchMax}
	switch code {
	case "both_pass":
		sBand = interval{lo: in.Scale.PassMin, hi: in.Scale.PassMax}
		pBand = interval{lo: in.PitchMM.PassMin, hi: in.PitchMM.PassMax}
	case "adjust_print":
		pBand = interval{lo: in.PitchMM.PassMin, hi: in.PitchMM.PassMax}
	case "replace_lens":
		sBand = interval{lo: in.Scale.PassMin, hi: in.Scale.PassMax}
	}
	sBand = interval{lo: max(sBand.lo, scaleRange.lo), hi: min(sBand.hi, scaleRange.hi)}
	sParts, pParts := []interval{sBand}, []interval{pBand}
	switch code {
	case "adjust_print", "adjust_both":
		sParts = subtractPass(sBand, in.Scale.PassMin, in.Scale.PassMax)
	}
	switch code {
	case "replace_lens", "adjust_both":
		pParts = subtractPass(pBand, in.PitchMM.PassMin, in.PitchMM.PassMax)
	}
	var rects []rect
	for _, s := range sParts {
		if s.hi <= s.lo {
			continue
		}
		for _, p := range pParts {
			if p.hi > p.lo {
				rects = append(rects, rect{s: s, p: p})
			}
		}
	}
	return rects
}

// subtractPass 返回 band 落在合格带 [passLo,passHi] 之外的零到两个区间。
func subtractPass(band interval, passLo, passHi float64) []interval {
	switch {
	case band.hi <= passLo || band.lo >= passHi:
		return []interval{band} // 整段在合格带一侧
	}
	var out []interval
	if band.lo < passLo {
		out = append(out, interval{lo: band.lo, hi: passLo})
	}
	if band.hi > passHi {
		out = append(out, interval{lo: passHi, hi: band.hi})
	}
	return out
}

// probe 在给定矩形内自适应查找任一可行 (s,P)，并返回一个可行 φ0。
func (z solver) probe(sBand, pBand interval) (s, P, phi float64, ok bool) {
	const coarse = 128
	const depth = 6
	samples := make([]float64, 0, coarse+8)
	samples = append(samples, sBand.lo, sBand.hi,
		max(sBand.lo, z.in.Scale.PassMin), min(sBand.hi, z.in.Scale.PassMax))
	for i := 1; i < coarse; i++ {
		samples = append(samples, sBand.lo+(sBand.hi-sBand.lo)*float64(i)/coarse)
	}
	slices.Sort(samples)
	samples = slices.Compact(samples)
	try := func(candidate float64) (float64, float64, float64, bool) {
		if candidate < sBand.lo || candidate > sBand.hi || !z.rulerOK(candidate) {
			return 0, 0, 0, false
		}
		P, phi, hit := z.firstPitch(candidate, pBand)
		return candidate, P, phi, hit
	}
	for _, candidate := range samples {
		if s, P, phi, hit := try(candidate); hit {
			return s, P, phi, true
		}
	}
	// 细分相邻样本间隙，避免漏掉狭窄的 s 可行缝。
	var recurse func(lo, hi float64, level int) (float64, float64, float64, bool)
	recurse = func(lo, hi float64, level int) (float64, float64, float64, bool) {
		if level == 0 {
			return 0, 0, 0, false
		}
		mid := (lo + hi) / 2
		if s, P, phi, hit := try(mid); hit {
			return s, P, phi, true
		}
		if s, P, phi, hit := recurse(lo, mid, level-1); hit {
			return s, P, phi, true
		}
		return recurse(mid, hi, level-1)
	}
	for i := 0; i < len(samples)-1; i++ {
		if s, P, phi, hit := recurse(samples[i], samples[i+1], depth); hit {
			return s, P, phi, true
		}
	}
	return 0, 0, 0, false
}

// firstPitch 在固定 s 下返回与 P 区间相交的第一个可行柱距及对应 φ0。
func (z solver) firstPitch(s float64, pBand interval) (P, phi float64, ok bool) {
	for _, state := range z.beatIntervals(s) {
		bounds := z.pitchBounds(s, state.b)
		lo, hi := max(bounds.lo, pBand.lo), min(bounds.hi, pBand.hi)
		if hi < lo || lo < z.in.PitchMM.SearchMin || hi > z.in.PitchMM.SearchMax {
			continue
		}
		P = (lo + hi) / 2
		phis := z.feasibleOffset(s, P)
		if len(phis) == 0 {
			continue
		}
		phi = (phis[0].lo + phis[0].hi) / 2
		return P, phi, true
	}
	return 0, 0, false
}

// pitchEnvelope 在定位尺允许的 s 区间上扫描柱距可行包络。
func (z solver) pitchEnvelope(scaleRange interval) []interval {
	const steps = 240
	var out []interval
	for i := 0; i <= steps; i++ {
		s := scaleRange.lo + (scaleRange.hi-scaleRange.lo)*float64(i)/steps
		if !z.rulerOK(s) {
			continue
		}
		for _, state := range z.beatIntervals(s) {
			bounds := z.pitchBounds(s, state.b)
			bounds.lo = max(bounds.lo, z.in.PitchMM.SearchMin)
			bounds.hi = min(bounds.hi, z.in.PitchMM.SearchMax)
			if bounds.hi > bounds.lo {
				out = append(out, bounds)
			}
		}
	}
	return mergeIntervals(out)
}

// buildParams 把一组可行参数回算到每个原测点。
func (z solver) buildParams(s, P, phi float64) Params {
	beat := z.beatPerMM(s, P)
	params := Params{
		Scale:            s,
		PitchMM:          P,
		OffsetTurns:      phi,
		ActualPrintPitch: z.nominalPitchMM * s,
		BeatPerMM:        beat,
		Ruler:            []RulerRow{},
		Phases:           []PhaseRow{},
	}
	x0 := z.in.Phases[0].SheetMM
	params.Ruler = z.rulerRows(s)
	for _, point := range z.in.Phases {
		predicted := phi + beat*(point.SheetMM-x0)
		whole := int(math.Round(predicted - point.Measured))
		unwrapped := point.Measured + float64(whole)
		residual := predicted - unwrapped
		params.Phases = append(params.Phases, PhaseRow{
			Label:          point.Label,
			SheetMM:        point.SheetMM,
			MeasuredTurns:  point.Measured,
			PredictedTurns: wrap1(predicted),
			UnwrappedTurns: unwrapped,
			WholeTurns:     whole,
			ResidualTurns:  residual,
			ToleranceTurns: point.Tol,
			Within:         math.Abs(residual) <= point.Tol,
		})
	}
	return params
}

// rulerRows 回算定位尺各标记的预测毫米间距与误差。
func (z solver) rulerRows(s float64) []RulerRow {
	first := z.in.Ruler[0].PixelX
	rows := make([]RulerRow, 0, len(z.in.Ruler))
	for _, point := range z.in.Ruler {
		nominal := (point.PixelX - first) * mmPerInch / z.in.DPI
		predicted := nominal * s
		err := point.Measured - predicted
		rows = append(rows, RulerRow{
			Label:       point.Label,
			PixelX:      point.PixelX,
			NominalMM:   nominal,
			MeasuredMM:  point.Measured,
			PredictedMM: predicted,
			ErrorMM:     err,
			ToleranceMM: z.in.RulerTolerance,
			Within:      math.Abs(err) <= z.in.RulerTolerance,
		})
	}
	return rows
}

