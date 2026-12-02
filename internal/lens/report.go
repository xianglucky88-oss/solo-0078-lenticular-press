package lens

type Share struct {
	Name     string   `json:"name"`
	Print    float64  `json:"print"`
	Observed *float64 `json:"observed"`
}
type Metrics struct {
	MeanAperture float64  `json:"mean_aperture"`
	Crosstalk    *float64 `json:"crosstalk"`
	Voids        bool     `json:"voids"`
	Shares       []Share  `json:"shares"`
}
type Report struct {
	Width    int     `json:"width"`
	Height   int     `json:"height"`
	Pitch    float64 `json:"pitch"`
	Observer int     `json:"observer"`
	Offset   float64 `json:"offset"`
	Slant    float64 `json:"slant"`
	Phase    float64 `json:"phase"`
	DPI      float64 `json:"dpi"`
	LPI      float64 `json:"lpi"`
	Print    []byte  `json:"print"`
	Proof    []byte  `json:"proof"`
	Aperture []byte  `json:"aperture"`
	Metrics  Metrics `json:"metrics"`
}
