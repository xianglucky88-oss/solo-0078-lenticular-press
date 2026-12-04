package lens

import "math"

type Weights [8]float64

// areaBefore is the CDF of a·u+b·v for uniform u and v on the unit square.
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
func coverage(p lattice, x, y int, shift float64) Weights {
	start, a, b := p.edges(x, y, shift)
	var out Weights
	from := int(math.Floor(start * float64(p.views)))
	to := int(math.Ceil((start + a + b) * float64(p.views)))
	prior := 0.0
	for strip := from; strip < to; strip++ {
		high := areaBefore(float64(strip+1)/float64(p.views)-start, a, b)
		out[modulo(strip, p.views)] += max(0, high-prior)
		prior = high
	}
	return out
}

// bandWeight 计算像素落在相位条带 [lo, hi)（按柱镜周期重复）内的面积份额。
func bandWeight(p lattice, x, y int, lo, hi float64) float64 {
	start, a, b := p.edges(x, y, 0)
	out := 0.0
	from := int(math.Floor(start))
	to := int(math.Ceil(start + a + b))
	for period := from; period < to; period++ {
		k := float64(period)
		out += max(0, areaBefore(hi+k-start, a, b)-areaBefore(lo+k-start, a, b))
	}
	return out
}
