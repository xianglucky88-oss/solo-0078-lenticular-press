package diagnosis

import (
	"math"
	"sort"
)

// bState 是一个拍频可行区间。
type bState struct {
	b    interval
	phis []interval
}

// beatIntervals 在固定 s 下求出满足全部相位测点的拍频 b 可行区间并集。
// 整数圈顺序枚举给出候选拍频段（相邻测点间允许任意整圈、跨零接缝由圆弧处理），
// 再以精确圆弧判定在细网格上重建连续可行区间：报出的每个拍频都真实可行，不漏解也不虚报。
func (z solver) beatIntervals(s float64) []bState {
	p0 := z.nominalPitchMM
	bMin := 1/z.in.PitchMM.SearchMax - 1/(p0*s)
	bMax := 1/z.in.PitchMM.SearchMin - 1/(p0*s)
	candidates := z.enumerateBeatCandidates(s, bMin, bMax)
	return z.scanExactIntervals(s, bMin, bMax, candidates)
}

// enumerateBeatCandidates 用整数圈枚举产出拍频候选区间（仅用于网格加密，不作为最终可行性）。
func (z solver) enumerateBeatCandidates(s, bMin, bMax float64) []interval {
	states := []bState{{
		b:    interval{lo: bMin, hi: bMax},
		phis: arcIntervals(z.in.Phases[0].Measured, z.in.Phases[0].Tol),
	}}
	x0 := z.in.Phases[0].SheetMM
	for _, point := range z.in.Phases[1:] {
		x := point.SheetMM - x0
		var next []bState
		for _, st := range states {
			kLo := int(math.Floor(st.b.lo*x - point.Tol - point.Measured))
			kHi := int(math.Ceil(st.b.hi*x + 1 + point.Tol - point.Measured))
			for k := kLo; k <= kHi; k++ {
				for _, phi := range st.phis {
					lo := (point.Measured + float64(k) - point.Tol - phi.hi) / x
					hi := (point.Measured + float64(k) + point.Tol - phi.lo) / x
					lo, hi = max(lo, st.b.lo), min(hi, st.b.hi)
					if hi > lo {
						next = append(next, bState{b: interval{lo: lo, hi: hi}, phis: st.phis})
					}
				}
			}
		}
		states = mergeBStates(next)
		if len(states) == 0 {
			return nil
		}
	}
	out := make([]interval, 0, len(states))
	for _, st := range states {
		out = append(out, st.b)
	}
	return mergeIntervals(out)
}

// exactBeatOK 在给定拍频 b 下用精确圆弧判定可行性。
func (z solver) exactBeatOK(s, b float64) bool {
	P := z.pitchAt(s, b)
	if P < z.in.PitchMM.SearchMin || P > z.in.PitchMM.SearchMax {
		return false
	}
	return len(z.feasibleOffset(s, P)) > 0
}

// scanExactIntervals 在细网格上用精确判定重建连续可行区间。
// 网格在候选段内额外加密，保证窄于全局网格的可行缝也能被采到。
func (z solver) scanExactIntervals(s, bMin, bMax float64, candidates []interval) []bState {
	const globalGrid = 240
	const fineGrid = 60
	samples := map[float64]struct{}{bMin: {}, bMax: {}}
	for i := 0; i <= globalGrid; i++ {
		samples[bMin+(bMax-bMin)*float64(i)/globalGrid] = struct{}{}
	}
	for _, c := range candidates {
		for j := 0; j <= fineGrid; j++ {
			samples[c.lo+(c.hi-c.lo)*float64(j)/fineGrid] = struct{}{}
		}
	}
	points := make([]float64, 0, len(samples))
	for v := range samples {
		points = append(points, v)
	}
	sort.Float64s(points)

	// 严格连续段扫描：仅当相邻两个可行网格点之间的中点也可行时才并入同一段，
	// 这样报出的区间内部不会夹入不可行点，也不会桥接两个被缝隙隔开的可行段。
	var out []bState
	runLo, runHi := 0.0, 0.0
	inRun := false
	prevOK := false
	prevB := 0.0
	for _, b := range points {
		ok := z.exactBeatOK(s, b)
		if ok && inRun && prevOK {
			mid := (prevB + b) / 2
			if !z.exactBeatOK(s, mid) {
				out = append(out, bState{b: interval{lo: runLo, hi: runHi}})
				runLo = b
			}
		}
		if ok && !inRun {
			runLo = b
			inRun = true
		}
		if ok {
			runHi = b
		}
		if !ok && inRun {
			out = append(out, bState{b: interval{lo: runLo, hi: runHi}})
			inRun = false
		}
		prevOK, prevB = ok, b
	}
	if inRun {
		out = append(out, bState{b: interval{lo: runLo, hi: runHi}})
	}
	return out
}

// mergeBStates 合并 b 区间相交的分支。
func mergeBStates(in []bState) []bState {
	if len(in) < 2 {
		return in
	}
	sort.Slice(in, func(i, j int) bool { return in[i].b.lo < in[j].b.lo })
	out := []bState{in[0]}
	for _, next := range in[1:] {
		last := &out[len(out)-1]
		if next.b.lo <= last.b.hi {
			if next.b.hi > last.b.hi {
				last.b.hi = next.b.hi
			}
			last.phis = mergeIntervals(append(last.phis, next.phis...))
		} else {
			out = append(out, next)
		}
	}
	return out
}

// pitchAt 由拍频 b 反解实体柱距 P = 1/(b + 1/(p0·s))。
func (z solver) pitchAt(s, b float64) float64 {
	return 1 / (b + 1/(z.nominalPitchMM*s))
}

// pitchBounds 把一个 b 区间映射成 P 区间（P 随 b 单调递减）。
func (z solver) pitchBounds(s float64, b interval) interval {
	pHi := z.pitchAt(s, b.lo)
	pLo := z.pitchAt(s, b.hi)
	return interval{lo: pLo, hi: pHi}
}

var categoryNames = map[string]string{
	"both_pass":    "打印与片材均合格",
	"adjust_print": "调整打印缩放",
	"replace_lens": "更换柱镜片材",
	"adjust_both":  "打印与片材两项都改",
}
