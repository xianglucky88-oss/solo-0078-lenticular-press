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

// 划痕装配的指标：受未测区影响时各量给透光范围对应的区间 [下限, 上限]。
type ScratchShare struct {
	Name     string      `json:"name"`
	Observed *[2]float64 `json:"observed"`
}
type ScratchMetrics struct {
	Measured  bool           `json:"measured"`
	Voids     bool           `json:"voids"`
	MeanLight [2]float64     `json:"mean_light"`
	Loss      [2]float64     `json:"loss"`
	Affected  float64        `json:"affected"`
	Crosstalk *[2]float64    `json:"crosstalk"`
	Shares    []ScratchShare `json:"shares"`
}
type ScratchReport struct {
	Proof     []byte         `json:"proof"`
	Remaining []byte         `json:"remaining"`
	Metrics   ScratchMetrics `json:"metrics"`
}
type Report struct {
	Width    int            `json:"width"`
	Height   int            `json:"height"`
	Pitch    float64        `json:"pitch"`
	Observer int            `json:"observer"`
	Offset   float64        `json:"offset"`
	Slant    float64        `json:"slant"`
	Phase    float64        `json:"phase"`
	DPI      float64        `json:"dpi"`
	LPI      float64        `json:"lpi"`
	Print    []byte         `json:"print"`
	Proof    []byte         `json:"proof"`
	Aperture []byte         `json:"aperture"`
	Metrics  Metrics        `json:"metrics"`
	Scratch  *ScratchReport `json:"scratch,omitempty"`
}
