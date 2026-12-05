package lens

import (
	"fmt"
	"math"
)

// 划痕资料：多边形按成品片材毫米坐标给出（原点为印面左上角，x 向右、y 向下），
// Transmission 为多边形内实测透过比例；Measured 为确认已测过的范围；
// Range 为未测区只能给出的透光范围，缺省 [0,1]。
type ScratchItem struct {
	Polygon      [][]float64 `json:"polygon"`
	Transmission float64     `json:"transmission"`
}
type Scratches struct {
	Items    []ScratchItem `json:"items"`
	Measured [][][]float64 `json:"measured"`
	Range    *[2]float64   `json:"range"`
}

func checkPolygon(raw [][]float64) error {
	if len(raw) < 3 || len(raw) > 512 {
		return fmt.Errorf("多边形需 3–512 个顶点")
	}
	area := 0.0
	for i, p := range raw {
		if len(p) != 2 {
			return fmt.Errorf("顶点需为 [x,y] 毫米坐标")
		}
		if math.IsNaN(p[0]) || math.IsNaN(p[1]) || math.IsInf(p[0], 0) || math.IsInf(p[1], 0) {
			return fmt.Errorf("顶点坐标需为有限值")
		}
		if math.Abs(p[0]) > 10000 || math.Abs(p[1]) > 10000 {
			return fmt.Errorf("顶点坐标超出片材范围")
		}
		q := raw[(i+1)%len(raw)]
		area += p[0]*q[1] - q[0]*p[1]
	}
	if math.Abs(area) < 1e-9 {
		return fmt.Errorf("多边形退化，面积为零")
	}
	return nil
}

func validateScratches(s *Scratches) error {
	if s == nil || len(s.Items) == 0 {
		return nil
	}
	if len(s.Items) > 32 {
		return fmt.Errorf("划痕数量需不超过 32")
	}
	if len(s.Measured) > 64 {
		return fmt.Errorf("已测范围数量需不超过 64")
	}
	if s.Range != nil && (s.Range[0] < 0 || s.Range[1] > 1 || s.Range[0] > s.Range[1]) {
		return fmt.Errorf("未测区透光范围需在 0–1 内且下限不超过上限")
	}
	for i, item := range s.Items {
		if e := checkPolygon(item.Polygon); e != nil {
			return fmt.Errorf("划痕 %d：%w", i+1, e)
		}
		if item.Transmission < 0 || item.Transmission > 1 {
			return fmt.Errorf("划痕 %d 的实测透过比例需在 0–1 内", i+1)
		}
	}
	for i, poly := range s.Measured {
		if e := checkPolygon(poly); e != nil {
			return fmt.Errorf("已测范围 %d：%w", i+1, e)
		}
	}
	return nil
}

type pt struct{ x, y float64 }

// edge 为垂直方向非退化的多边形边，y0 < y1。
type edge struct{ x0, y0, x1, y1 float64 }

func makeEdge(a, b pt) (edge, bool) {
	if math.Abs(a.y-b.y) < 1e-15 {
		return edge{}, false
	}
	if a.y > b.y {
		a, b = b, a
	}
	return edge{a.x, a.y, b.x, b.y}, true
}

func (e edge) at(y float64) float64 { return e.x0 + (e.x1-e.x0)*(y-e.y0)/(e.y1-e.y0) }

// poly 为像素坐标下的多边形：edges 供扫描线求交，hedges 为水平边，
// 仅用于判断边是否擦过像素；rows/hrows 按印样行索引。
type poly struct {
	edges                  []edge
	hedges                 []edge
	minX, minY, maxX, maxY float64
	rows                   [][]int
	hrows                  [][]int
}

func buildPoly(points []pt, height int) poly {
	p := poly{minX: points[0].x, minY: points[0].y, maxX: points[0].x, maxY: points[0].y}
	for _, q := range points {
		p.minX, p.maxX = min(p.minX, q.x), max(p.maxX, q.x)
		p.minY, p.maxY = min(p.minY, q.y), max(p.maxY, q.y)
	}
	for i, a := range points {
		b := points[(i+1)%len(points)]
		if e, ok := makeEdge(a, b); ok {
			p.edges = append(p.edges, e)
		} else if math.Abs(a.x-b.x) > 1e-15 {
			if a.x > b.x {
				a, b = b, a
			}
			p.hedges = append(p.hedges, edge{a.x, a.y, b.x, b.y})
		}
	}
	if height > 0 {
		p.rows = make([][]int, height)
		for i, e := range p.edges {
			lo := max(int(math.Floor(e.y0)), 0)
			hi := min(int(math.Ceil(e.y1))-1, height-1)
			for r := lo; r <= hi; r++ {
				p.rows[r] = append(p.rows[r], i)
			}
		}
		p.hrows = make([][]int, height)
		for i, e := range p.hedges {
			r := int(math.Floor(e.y0))
			if e.y0 == float64(r) || r < 0 || r >= height {
				continue // 恰好在行界上的水平边不穿过任何像素内部
			}
			p.hrows[r] = append(p.hrows[r], i)
		}
	}
	return p
}

// inside 按水平射线奇偶规则判断点是否在多边形内。
func (p poly) inside(x, y float64) bool {
	inside := false
	for _, e := range p.edges {
		if e.y0 <= y && y < e.y1 && e.at(y) > x {
			inside = !inside
		}
	}
	return inside
}

func (p poly) rowEdges(y int) []edge {
	idx := p.rows[y]
	out := make([]edge, len(idx))
	for i, k := range idx {
		out[i] = p.edges[k]
	}
	return out
}

// prepared 为换算到印样像素坐标后的划痕装配。
type prepared struct {
	items    []preparedItem
	measured []poly
	lo       float64
	mid      float64
	hi       float64
}

type preparedItem struct {
	val  float64
	poly poly
}

func prepareScratches(s *Scratches, dpi float64, height int) *prepared {
	lo, hi := 0.0, 1.0
	if s.Range != nil {
		lo, hi = s.Range[0], s.Range[1]
	}
	out := &prepared{lo: lo, mid: 0.5 * (lo + hi), hi: hi}
	scale := dpi / 25.4
	convert := func(raw [][]float64) poly {
		pts := make([]pt, len(raw))
		for i, p := range raw {
			pts[i] = pt{p[0] * scale, p[1] * scale}
		}
		return buildPoly(pts, height)
	}
	for _, item := range s.Items {
		out.items = append(out.items, preparedItem{item.Transmission, convert(item.Polygon)})
	}
	for _, raw := range s.Measured {
		out.measured = append(out.measured, convert(raw))
	}
	return out
}

// nearPixel 报告边（已确认与当前行相交）在 x 方向是否擦过像素方格。
func nearPixel(e edge, fx float64) bool {
	return max(e.x0, e.x1) >= fx && min(e.x0, e.x1) <= fx+1
}

// attenuate 计算像素 (x,y) 的观察窗在划痕装配后的剩余面积。
// 划痕只衰减恰好落入其范围的观察窗；重叠划痕各自独立衰减（透过率相乘）；
// 未测区按未知值 u 分别取 lo、mid、hi 求值。返回三个剩余面积及是否受未测区影响。
func (p *prepared) attenuate(g lattice, x, y int, shift float64, observer int, w float64) (float64, float64, float64, bool) {
	if w <= 1e-15 {
		return 0, 0, 0, false // 观察窗看不到的视条不受划痕影响
	}
	fx, fy := float64(x), float64(y)
	var cand []*preparedItem
	for i := range p.items {
		it := &p.items[i]
		if it.poly.maxX >= fx && it.poly.minX <= fx+1 && it.poly.maxY >= fy && it.poly.minY <= fy+1 {
			cand = append(cand, it)
		}
	}
	if len(cand) == 0 {
		return w, w, w, false
	}
	// 快道：像素方格内没有任何划痕边或已测范围边，透过率在像素内恒定。
	free := true
	for _, it := range cand {
		for _, k := range it.poly.rows[y] {
			if free = !nearPixel(it.poly.edges[k], fx); !free {
				break
			}
		}
		if !free {
			break
		}
		for _, k := range it.poly.hrows[y] {
			if free = !nearPixel(it.poly.hedges[k], fx); !free {
				break
			}
		}
		if !free {
			break
		}
	}
	for _, mp := range p.measured {
		if !free {
			break
		}
		for _, k := range mp.rows[y] {
			if free = !nearPixel(mp.edges[k], fx); !free {
				break
			}
		}
		if free {
			for _, k := range mp.hrows[y] {
				if free = !nearPixel(mp.hedges[k], fx); !free {
					break
				}
			}
		}
	}
	if free {
		cx, cy := fx+0.5, fy+0.5
		measured := false
		for _, mp := range p.measured {
			if measured = mp.inside(cx, cy); measured {
				break
			}
		}
		tLo, tMid, tHi, unm := 1.0, 1.0, 1.0, false
		for _, it := range cand {
			if !it.poly.inside(cx, cy) {
				continue
			}
			if measured {
				tLo, tMid, tHi = tLo*it.val, tMid*it.val, tHi*it.val
			} else {
				tLo, tMid, tHi, unm = tLo*p.lo, tMid*p.mid, tHi*p.hi, true
			}
		}
		return w * tLo, w * tMid, w * tHi, unm
	}
	regions := make([]region, 0, len(cand)+len(p.measured))
	for _, it := range cand {
		regions = append(regions, region{edges: it.poly.rowEdges(y), scratch: true, val: it.val})
	}
	for _, mp := range p.measured {
		regions = append(regions, region{edges: mp.rowEdges(y)})
	}
	lo, mid, hi, unm := 0.0, 0.0, 0.0, false
	for _, piece := range windowPieces(g, x, y, shift, observer) {
		l, m, h, u := integrateWindow(piece, regions, p.lo, p.mid, p.hi)
		lo, mid, hi, unm = lo+l, mid+m, hi+h, unm || u
	}
	return lo, mid, hi, unm
}

// windowPieces 求像素 (x,y) 内属于观察视图条带的区域（凸片，至多两片）。
func windowPieces(g lattice, x, y int, shift float64, observer int) [][]pt {
	n := g.views
	base := g.offset + float64(x)*g.ax + float64(y)*g.ay + shift
	umin := base + min(0, g.ax) + min(0, g.ay)
	umax := base + max(0, g.ax) + max(0, g.ay)
	o := float64(observer) / float64(n)
	w := 1 / float64(n)
	fx, fy := float64(x), float64(y)
	square := []pt{{fx, fy}, {fx + 1, fy}, {fx + 1, fy + 1}, {fx, fy + 1}}
	var pieces [][]pt
	for k := int(math.Floor(umin - o - w)); float64(k)+o < umax; k++ {
		lo, hi := float64(k)+o, float64(k)+o+w
		L, U := max(lo, umin), min(hi, umax)
		if L >= U {
			continue
		}
		piece := clipHalf(square, g, x, y, base, L, true)
		if len(piece) > 0 {
			piece = clipHalf(piece, g, x, y, base, U, false)
		}
		if len(piece) >= 3 {
			pieces = append(pieces, piece)
		}
	}
	return pieces
}

// clipHalf 以半平面 u ≥ c（keepAbove）或 u ≤ c 裁剪凸多边形。
func clipHalf(poly []pt, g lattice, x, y int, base, c float64, keepAbove bool) []pt {
	var out []pt
	for i, a := range poly {
		b := poly[(i+1)%len(poly)]
		va := base + g.ax*(a.x-float64(x)) + g.ay*(a.y-float64(y)) - c
		vb := base + g.ax*(b.x-float64(x)) + g.ay*(b.y-float64(y)) - c
		if !keepAbove {
			va, vb = -va, -vb
		}
		if va >= 0 {
			out = append(out, a)
		}
		if va > 0 && vb < 0 || va < 0 && vb > 0 {
			t := va / (va - vb)
			out = append(out, pt{a.x + t*(b.x-a.x), a.y + t*(b.y-a.y)})
		}
	}
	return out
}
