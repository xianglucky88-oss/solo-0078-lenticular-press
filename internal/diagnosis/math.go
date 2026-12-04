package diagnosis

import "math"

const mmPerInch = 25.4

// epsilon 吸收容差临界处的浮点抖动，量级远小于任何实际测量容差。
const epsilon = 1e-10

type interval struct{ lo, hi float64 }

// solver 持有一次诊断的固定几何量与工单。
type solver struct {
	in             Input
	nominalPitchMM float64 // 名义打印周期（毫米）= 每柱像素数(DPI/LPI) × 每像素毫米数(25.4/DPI)
	nominalLensMM  float64 // 名义实体柱距（毫米）= 25.4/LPI
}

// wrap1 把任意值折回 [0,1)。
func wrap1(v float64) float64 {
	v = math.Mod(v, 1)
	if v < 0 {
		v += 1
	}
	return v
}

// wrapDistance 取 (-0.5,0.5] 内的有向最短绕圈距离。
func wrapDistance(a, b float64) float64 {
	d := math.Mod(a-b, 1)
	if d > 0.5 {
		d -= 1
	} else if d <= -0.5 {
		d += 1
	}
	return d
}

// arcIntervals 把圆上以 center 为中心、半径 r 的弧（r<0.5）展开为 [0,1) 内的连通段；跨接缝时拆两段。
func arcIntervals(center, r float64) []interval {
	out := make([]interval, 0, 2)
	lo, hi := center-r, center+r
	for k := math.Floor(lo); k <= math.Floor(hi); k++ {
		seg := interval{lo: max(0, lo-k), hi: min(1, hi-k)}
		if seg.hi > seg.lo {
			out = append(out, seg)
		}
	}
	if len(out) == 0 {
		// 数值边界兜底：退化为中心点。
		return []interval{{lo: center, hi: center}}
	}
	return out
}

// intersectArc 用允许弧裁剪当前 φ0 可行区间集合，全部以 [0,1) 内线段表示。
func intersectArc(active []interval, center, r float64) []interval {
	arcs := arcIntervals(center, r)
	var out []interval
	for _, seg := range active {
		for _, arc := range arcs {
			lo, hi := max(seg.lo, arc.lo), min(seg.hi, arc.hi)
			if hi+epsilon >= lo {
				out = append(out, interval{lo: lo, hi: hi})
			}
		}
	}
	return mergeIntervals(out)
}

func mergeIntervals(in []interval) []interval {
	if len(in) < 2 {
		return in
	}
	out := []interval{in[0]}
	for _, next := range in[1:] {
		last := &out[len(out)-1]
		if next.lo <= last.hi {
			if next.hi > last.hi {
				last.hi = next.hi
			}
		} else {
			out = append(out, next)
		}
	}
	return out
}

// beatPerMM 返回拍频 b = 1/P - 1/(p0·s)，单位为圈/毫米。
func (z solver) beatPerMM(s, P float64) float64 {
	return 1/P - 1/(z.nominalPitchMM*s)
}

// feasibleOffset 返回该 (s,P) 下同时满足全部相位测点的 φ0 区间集合；为空即不可行。
func (z solver) feasibleOffset(s, P float64) []interval {
	active := []interval{{lo: 0, hi: 1}}
	x0 := z.in.Phases[0].SheetMM
	beat := z.beatPerMM(s, P)
	for _, point := range z.in.Phases {
		center := wrap1(point.Measured - beat*(point.SheetMM-x0))
		active = intersectArc(active, center, point.Tol)
		if len(active) == 0 {
			return nil
		}
	}
	return active
}

// rulerScaleInterval 由全部定位尺标记联合推断打印比例 s 的闭区间，再与搜索范围相交。
func (z solver) rulerScaleInterval() interval {
	first := z.in.Ruler[0].PixelX
	lo, hi := z.in.Scale.SearchMin, z.in.Scale.SearchMax
	for _, point := range z.in.Ruler[1:] {
		nominal := (point.PixelX - first) * mmPerInch / z.in.DPI
		a, b := (point.Measured-z.in.RulerTolerance)/nominal, (point.Measured+z.in.RulerTolerance)/nominal
		lo, hi = max(lo, a), min(hi, b)
	}
	return interval{lo: lo, hi: hi}
}

// rulerOK 判断 s 是否同时满足定位尺全部标记。
func (z solver) rulerOK(s float64) bool {
	first := z.in.Ruler[0].PixelX
	for _, point := range z.in.Ruler[1:] {
		nominal := (point.PixelX - first) * mmPerInch / z.in.DPI
		if math.Abs(point.Measured-nominal*s) > z.in.RulerTolerance {
			return false
		}
	}
	return true
}

