package lens

import (
	"math"
	"sort"
)

// region 为参与窗区积分的多边形区域：划痕带实测透过比例，
// 已测范围只决定落点是否可按实测值计算。
type region struct {
	edges   []edge
	scratch bool
	val     float64
}

// integrateWindow 在凸窗区域 win 上积分透过率乘积：实测点取各划痕实测值，
// 未测点取未知值 u（分别按 uLo、uMid、uHi 求值）。返回三个积分值及是否受未测区影响。
// 方法：沿 y 扫描，在所有顶点和边交点间切出梯形条带；条带内各边界是 y 的线性函数，
// 每个原子小段上覆盖关系恒定，面积按梯形公式精确求积。
func integrateWindow(win []pt, regions []region, uLo, uMid, uHi float64) (lo, mid, hi float64, unm bool) {
	wy0, wy1 := win[0].y, win[0].y
	for _, q := range win {
		wy0, wy1 = min(wy0, q.y), max(wy1, q.y)
	}
	if wy1-wy0 < 1e-15 {
		return
	}
	var wEdges []edge
	for i, a := range win {
		if e, ok := makeEdge(a, win[(i+1)%len(win)]); ok {
			wEdges = append(wEdges, e)
		}
	}
	ys := []float64{wy0, wy1}
	keep := func(y float64) {
		if y > wy0+1e-12 && y < wy1-1e-12 {
			ys = append(ys, y)
		}
	}
	for _, e := range wEdges {
		keep(e.y0)
		keep(e.y1)
	}
	rEdges := make([][]edge, len(regions))
	all := append([]edge{}, wEdges...)
	for i := range regions {
		for _, e := range regions[i].edges {
			if e.y1 <= wy0 || e.y0 >= wy1 {
				continue
			}
			rEdges[i] = append(rEdges[i], e)
			all = append(all, e)
			keep(e.y0)
			keep(e.y1)
		}
	}
	for i := 0; i < len(all); i++ {
		for j := i + 1; j < len(all); j++ {
			if y, ok := crossY(all[i], all[j]); ok {
				keep(y)
			}
		}
	}
	sort.Float64s(ys)
	ys = dedup(ys)
	for s := 0; s+1 < len(ys); s++ {
		ya, yb := ys[s], ys[s+1]
		if yb-ya < 1e-15 {
			continue
		}
		ym := 0.5 * (ya + yb)
		var wActive []edge
		for _, e := range wEdges {
			if e.y0 <= ym && ym < e.y1 {
				wActive = append(wActive, e)
			}
		}
		if len(wActive) != 2 {
			continue
		}
		sortEdges(wActive, ym)
		wLo, wHi := wActive[0], wActive[1]
		cross := make([][]edge, len(regions))
		bounds := []edge{wLo, wHi}
		for i := range regions {
			for _, e := range rEdges[i] {
				if e.y0 <= ym && ym < e.y1 {
					cross[i] = append(cross[i], e)
				}
			}
			sortEdges(cross[i], ym)
			bounds = append(bounds, cross[i]...)
		}
		sortEdges(bounds, ym)
		for k := 0; k+1 < len(bounds); k++ {
			f, g := bounds[k], bounds[k+1]
			m := 0.5 * (f.at(ym) + g.at(ym))
			if m <= wLo.at(ym) || m >= wHi.at(ym) {
				continue // 窗区之外
			}
			wa, wb := g.at(ya)-f.at(ya), g.at(yb)-f.at(yb)
			wa, wb = max(wa, 0), max(wb, 0)
			area := (yb - ya) * 0.5 * (wa + wb)
			if area <= 1e-18 {
				continue
			}
			measured := false
			for i := range regions {
				if !regions[i].scratch && insideAt(cross[i], ym, m) {
					measured = true
					break
				}
			}
			pLo, pMid, pHi, covered := 1.0, 1.0, 1.0, false
			for i := range regions {
				if !regions[i].scratch || !insideAt(cross[i], ym, m) {
					continue
				}
				covered = true
				if measured {
					pLo, pMid, pHi = pLo*regions[i].val, pMid*regions[i].val, pHi*regions[i].val
				} else {
					pLo, pMid, pHi = pLo*uLo, pMid*uMid, pHi*uHi
				}
			}
			if covered && !measured {
				unm = true
			}
			lo += area * pLo
			mid += area * pMid
			hi += area * pHi
		}
	}
	return
}

// insideAt 按 ym 处已排序的交点判断 x 是否落在区域内（奇偶规则）。
func insideAt(sorted []edge, ym, x float64) bool {
	inside := false
	for _, e := range sorted {
		if e.at(ym) < x {
			inside = !inside
		} else {
			break
		}
	}
	return inside
}

// crossY 求两条边交点的 y 坐标；仅当交点严格位于两边内部时返回 true。
func crossY(a, b edge) (float64, bool) {
	ma := (a.x1 - a.x0) / (a.y1 - a.y0)
	mb := (b.x1 - b.x0) / (b.y1 - b.y0)
	den := ma - mb
	if math.Abs(den) < 1e-18 {
		return 0, false
	}
	y := (b.x0 - a.x0 + ma*a.y0 - mb*b.y0) / den
	if y <= max(a.y0, b.y0) || y >= min(a.y1, b.y1) {
		return 0, false
	}
	return y, true
}

func sortEdges(es []edge, ym float64) {
	sort.Slice(es, func(i, j int) bool { return es[i].at(ym) < es[j].at(ym) })
}

func dedup(ys []float64) []float64 {
	out := ys[:0]
	for _, y := range ys {
		if len(out) == 0 || y-out[len(out)-1] > 1e-11 {
			out = append(out, y)
		}
	}
	return out
}
