package lens

type View struct {
	Name string `json:"name"`
	PNG  []byte `json:"png"`
}
type Input struct {
	Views     []View     `json:"views"`
	DPI       float64    `json:"dpi"`
	LPI       float64    `json:"lpi"`
	Slant     float64    `json:"slant"`
	Phase     float64    `json:"phase"`
	Offset    float64    `json:"offset"`
	Observer  int        `json:"observer"`
	Scratches *Scratches `json:"scratches"`
}
