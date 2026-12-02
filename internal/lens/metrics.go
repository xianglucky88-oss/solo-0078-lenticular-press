package lens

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
