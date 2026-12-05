package lens

import "math"

type totals struct {
	printed  Weights
	observed Weights
	aperture float64
}

func (m *totals) record(p pixel, aperture float64) {
	m.aperture += aperture
	for i, w := range p.view {
		m.printed[i] += w
		m.observed[i] += w * aperture
	}
}
func (m totals) metrics(views []View, area, observer int) Metrics {
	var out Metrics
	out.MeanAperture = m.aperture / float64(area)
	out.Voids = m.aperture < 1e-12
	for i, view := range views {
		row := Share{Name: view.Name, Print: m.printed[i] / float64(area)}
		if !out.Voids {
			fraction := m.observed[i] / m.aperture
			row.Observed = &fraction
			if i == observer {
				loss := 1 - fraction
				out.Crosstalk = &loss
			}
		}
		out.Shares = append(out.Shares, row)
	}
	return out
}

// scratchTotals 累积装划痕柱镜后的剩余光：lo/hi 为未测区透光范围两端的取值。
type scratchTotals struct {
	lightLo, lightHi float64
	obsLo, obsHi     Weights
	unmeasured       bool
}

func (s *scratchTotals) record(p pixel, lo, hi float64, unm bool) {
	s.lightLo += lo
	s.lightHi += hi
	for i, w := range p.view {
		s.obsLo[i] += w * lo
		s.obsHi[i] += w * hi
	}
	s.unmeasured = s.unmeasured || unm
}

// metrics 汇总划痕装配指标：平均剩余光按实际漏光计，不向无遮挡归一；
// 仍有光时各视图占比按剩余光归一；无光或实测不足分别用 Voids、Measured 区分。
func (s scratchTotals) metrics(views []View, area, observer int, aperture float64) ScratchMetrics {
	out := ScratchMetrics{Measured: !s.unmeasured}
	n := float64(area)
	out.MeanLight = [2]float64{s.lightLo / n, s.lightHi / n}
	if aperture > 1e-12 {
		out.Loss = [2]float64{1 - s.lightHi/aperture, 1 - s.lightLo/aperture}
		out.Affected = (s.lightHi - s.lightLo) / aperture
	}
	out.Voids = aperture <= 1e-12 || s.lightHi <= 1e-12
	if out.Voids {
		return out
	}
	for i, view := range views {
		lo, hi := math.Inf(1), math.Inf(-1)
		if s.lightLo > 1e-12 {
			v := s.obsLo[i] / s.lightLo
			lo, hi = min(lo, v), max(hi, v)
		}
		if s.lightHi > 1e-12 {
			v := s.obsHi[i] / s.lightHi
			lo, hi = min(lo, v), max(hi, v)
		}
		r := [2]float64{lo, hi}
		out.Shares = append(out.Shares, ScratchShare{Name: view.Name, Observed: &r})
		if i == observer {
			out.Crosstalk = &[2]float64{1 - hi, 1 - lo}
		}
	}
	return out
}
