package diagnosis

// Input 是平直竖柱试印诊断工单。只处理斜角为零的竖柱，柱镜与印纹周期都沿横向。
type Input struct {
	// 名义打印周期以每英寸像素（DPI）与每英寸柱数（LPI）给出。
	DPI float64 `json:"dpi"`
	LPI float64 `json:"lpi"`

	// 定位尺读数：标记的横向像素坐标、相对首标记的实测毫米间距及允许误差（毫米）。
	RulerTolerance float64      `json:"ruler_tolerance_mm"`
	Ruler          []RulerPoint `json:"ruler"`

	// 印张内测点：横向毫米位置、（柱镜相位−印纹相位）的模一实测值与允许误差（圈）。
	Phases []PhasePoint `json:"phases"`

	// 打印横向比例（实际/名义）与实体柱距（毫米）各自的搜索范围与合格范围。
	Scale      Bound `json:"scale"`
	PitchMM    Bound `json:"pitch_mm"`
	ReuseSheet bool  `json:"reuse_original_sheet"`
}

// Bound 同时给出允许搜索范围与合格范围，二者均为闭区间。
type Bound struct {
	SearchMin   float64 `json:"search_min"`
	SearchMax   float64 `json:"search_max"`
	PassMin     float64 `json:"pass_min"`
	PassMax     float64 `json:"pass_max"`
}

// RulerPoint 是定位尺上一个标记的实测记录。
type RulerPoint struct {
	Label    string  `json:"label"`
	PixelX   float64 `json:"pixel_x"`
	Measured float64 `json:"measured_mm"`
}

// PhasePoint 是印张内一个横向位置的相位实测记录，相位以一柱为一圈，读数取模一。
type PhasePoint struct {
	Label    string  `json:"label"`
	SheetMM  float64 `json:"sheet_mm"`
	Measured float64 `json:"phase_turns"`
	Tol      float64 `json:"tolerance_turns"`
}

// RulerRow 回放到原测点的定位尺核对结果。
type RulerRow struct {
	Label       string  `json:"label"`
	PixelX      float64 `json:"pixel_x"`
	NominalMM   float64 `json:"nominal_mm"`
	MeasuredMM  float64 `json:"measured_mm"`
	PredictedMM float64 `json:"predicted_mm"`
	ErrorMM     float64 `json:"error_mm"`
	ToleranceMM float64 `json:"tolerance_mm"`
	Within      bool    `json:"within_tolerance"`
}

// PhaseRow 回放到原测点的相位核对结果，并保留跨整圈的展开信息。
type PhaseRow struct {
	Label          string  `json:"label"`
	SheetMM        float64 `json:"sheet_mm"`
	MeasuredTurns  float64 `json:"measured_turns"`
	PredictedTurns float64 `json:"predicted_turns"`
	UnwrappedTurns float64 `json:"unwrapped_turns"`
	WholeTurns     int     `json:"whole_turns_added"`
	ResidualTurns  float64 `json:"residual_turns"`
	ToleranceTurns float64 `json:"tolerance_turns"`
	Within         bool    `json:"within_tolerance"`
}

// Params 是一组能解释全部实测的纠偏参数，可回算到每个原测点。
type Params struct {
	Scale             float64    `json:"scale"`
	PitchMM           float64    `json:"pitch_mm"`
	OffsetTurns       float64    `json:"offset_turns"`
	ActualPrintPitch  float64    `json:"actual_print_pitch_mm"`
	BeatPerMM         float64    `json:"beat_per_mm"`
	Ruler             []RulerRow  `json:"ruler"`
	Phases            []PhaseRow  `json:"phases"`
}

// Category 是一个纠偏类别及其代表参数。
type Category struct {
	Code      string `json:"code"`
	Name      string `json:"name"`
	ScalePass bool   `json:"scale_pass"`
	PitchPass bool   `json:"pitch_pass"`
	Params    Params `json:"representative_params"`
}

// Range1D 是某参数在全部实测约束下的可行推断范围。
type Range1D struct {
	Min float64 `json:"min"`
	Max float64 `json:"max"`
}

// Report 是诊断报告。
type Report struct {
	SlantOnly        bool       `json:"straight_vertical_only"`
	NominalPitchMM   float64    `json:"nominal_print_pitch_mm"`
	NominalLensMM    float64    `json:"nominal_lens_pitch_mm"`
	Ruler            []RulerRow `json:"ruler"`
	ScaleFeasible    *Range1D   `json:"scale_feasible"`
	PitchFeasible    *Range1D   `json:"pitch_feasible"`
	Categories       []Category `json:"categories"`
	Verdict          string     `json:"verdict"`
	VerdictLabel     string     `json:"verdict_label"`
	ReuseOriginal    bool       `json:"reused_original_sheet_and_proof"`
}
