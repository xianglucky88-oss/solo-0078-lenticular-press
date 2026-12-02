package lens

import "math"

type lattice struct {
	pitch  float64
	ax     float64
	ay     float64
	offset float64
	views  int
}

func physical(in Input) lattice {
	pitch := in.DPI / in.LPI
	radians := in.Slant * math.Pi / 180
	return lattice{pitch, math.Cos(radians) / pitch, -math.Sin(radians) / pitch, in.Phase, len(in.Views)}
}
func (p lattice) edges(x, y int, shift float64) (float64, float64, float64) {
	low := p.offset + float64(x)*p.ax + float64(y)*p.ay + shift + min(0, p.ay)
	return low, p.ax, math.Abs(p.ay)
}
func modulo(value, n int) int { return ((value % n) + n) % n }
