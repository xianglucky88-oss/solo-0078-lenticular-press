// Package calib 实现换供应商柱镜的实测响应校准：
// 以连续柱周期坐标上的分段透过率为未知量，用试条亮度的误差区间建立
// 线性可行域，经拟合、留出核对后传播到同规格印样的观察颜色范围。
package calib

import "math"

// areaBefore 是单位正方形上均匀 u、v 时 a·u+b·v 的 CDF。
// 与 internal/lens.areaBefore 同一公式，保证校准几何与印样编织坐标一致。
func areaBefore(t, a, b float64) float64 {
	if t <= 0 {
		return 0
	}
	if t >= a+b {
		return 1
	}
	if b > a {
		a, b = b, a
	}
	if b < 1e-12 {
		return t / a
	}
	switch {
	case t < b:
		return t * t / (2 * a * b)
	case t < a:
		return (t - b/2) / a
	default:
		over := a + b - t
		return 1 - over*over/(2*a*b)
	}
}

// Sheet 描述试条/印样片材的像素—相位坐标。相位 q 以柱镜周期为单位，
// 柱接缝位于 q 的整数处；q 沿片材像素连续延伸，不做取模截断。
type Sheet struct {
	DPI   float64 `json:"dpi"`
	LPI   float64 `json:"lpi"`
	Slant float64 `json:"slant"`
	Phase float64 `json:"phase"`
}

func (s Sheet) pitch() float64 { return s.DPI / s.LPI }

// pixelPhase 返回像素 (x,y) 单位正方形内 q = low + a·u + b·v 的参数，
// 约定与 lens.lattice.edges 完全相同（斜角换向后用 v 镜像保证 CDF 形式）。
func pixelPhase(s Sheet, x, y int) (low, a, b float64) {
	pitch := s.pitch()
	rad := s.Slant * math.Pi / 180
	ax := math.Cos(rad) / pitch
	ay := -math.Sin(rad) / pitch
	low = s.Phase + float64(x)*ax + float64(y)*ay + math.Min(0, ay)
	return low, ax, math.Abs(ay)
}

func clamp01(v float64) float64 {
	return math.Max(0, math.Min(1, v))
}

// intervalMass 返回像素面积中相位 q 落在闭区间 [lo,hi] 的面积份额。
// 区间使用未取模的连续坐标，因此跨柱接缝的亮带/测窗可直接求交。
func intervalMass(low, a, b, lo, hi float64) float64 {
	if hi <= lo {
		return 0
	}
	return clamp01(areaBefore(hi-low, a, b) - areaBefore(lo-low, a, b))
}

// copies 返回基础区间 [base0,base1] 按周期 1 平铺后与 [qmin,qmax] 相交的拷贝。
func copies(base0, base1, qmin, qmax float64) [][2]float64 {
	var out [][2]float64
	n0 := int(math.Ceil(qmin - base1))
	n1 := int(math.Floor(qmax - base0))
	for n := n0; n <= n1; n++ {
		out = append(out, [2]float64{base0 + float64(n), base1 + float64(n)})
	}
	return out
}

// Rect 是片材像素坐标系中的半开测窗 [X0,X1)×[Y0,Y1)。
type Rect struct {
	X0 int `json:"x0"`
	Y0 int `json:"y0"`
	X1 int `json:"x1"`
	Y1 int `json:"y1"`
}

func (r Rect) pixels() int { return (r.X1 - r.X0) * (r.Y1 - r.Y0) }

// Segment 是工单给出的周期性相位分段；[Start,End] 是一个基础周期内的
// 区间，引擎按整数周期向连续坐标两侧平铺。分段应首尾相接覆盖一个周期。
type Segment struct {
	ID    string  `json:"id"`
	Label string  `json:"label"`
	Start float64 `json:"start"`
	End   float64 `json:"end"`
}

// SegmentCoefficients 计算一条实测记录的几何系数 a_k：
// 测窗内每个像素按其在像素内的实际相位面积，统计“亮带（连续区间）
// 与第 k 个相位分段所有周期拷贝的交集”，再对测窗像素面积取平均。
// 返回的系数满足 Σ_k a_k = 亮带在测窗内的平均覆盖份额（≤1）。
func SegmentCoefficients(segs []Segment, sheet Sheet, win Rect, bandLo, bandHi float64) []float64 {
	out := make([]float64, len(segs))
	count := 0
	for y := win.Y0; y < win.Y1; y++ {
		for x := win.X0; x < win.X1; x++ {
			low, a, b := pixelPhase(sheet, x, y)
			qmin, qmax := low, low+a+b
			for k, seg := range segs {
				for _, cp := range copies(seg.Start, seg.End, qmin, qmax) {
					lo := math.Max(bandLo, cp[0])
					hi := math.Min(bandHi, cp[1])
					if hi > lo {
						out[k] += intervalMass(low, a, b, lo, hi)
					}
				}
			}
			count++
		}
	}
	if count > 0 {
		for k := range out {
			out[k] /= float64(count)
		}
	}
	return out
}

// PixelSegmentMass 返回单个像素内各相位分段的面积份额（和为 1）。
func PixelSegmentMass(segs []Segment, sheet Sheet, x, y int) []float64 {
	out := make([]float64, len(segs))
	low, a, b := pixelPhase(sheet, x, y)
	qmin, qmax := low, low+a+b
	for k, seg := range segs {
		for _, cp := range copies(seg.Start, seg.End, qmin, qmax) {
			out[k] += intervalMass(low, a, b, cp[0], cp[1])
		}
		out[k] = clamp01(out[k])
	}
	return out
}

// JointViewSegment 计算单个像素内“原稿物理视条 i 的周期区间
// [i/n,(i+1)/n) 与工单分段 k”的联合面积份额 g[i][k]。
// 两套分区都在同一连续 q 坐标上求交，因此错位/跨缝/像素内切分都按
// 实际面积处理；Σ_k g[i][k] 等于该像素属于视条 i 的面积（与 lens.coverage 一致）。
func JointViewSegment(nViews int, sheet Sheet, x, y int, segs []Segment) [][]float64 {
	g := make([][]float64, nViews)
	for i := range g {
		g[i] = make([]float64, len(segs))
	}
	low, a, b := pixelPhase(sheet, x, y)
	qmin, qmax := low, low+a+b
	for i := 0; i < nViews; i++ {
		v0 := float64(i) / float64(nViews)
		v1 := float64(i+1) / float64(nViews)
		for _, vc := range copies(v0, v1, qmin, qmax) {
			for k, seg := range segs {
				for _, sc := range copies(seg.Start, seg.End, math.Max(vc[0], qmin), math.Min(vc[1], qmax)) {
					lo := math.Max(vc[0], sc[0])
					hi := math.Min(vc[1], sc[1])
					if hi > lo {
						g[i][k] += intervalMass(low, a, b, lo, hi)
					}
				}
			}
		}
		for k := range g[i] {
			g[i][k] = clamp01(g[i][k])
		}
	}
	return g
}
