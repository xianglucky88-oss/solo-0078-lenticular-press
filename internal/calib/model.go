package calib

import "local/lenticular-press/internal/lens"

// Measurement 是一次实测：亮带在连续相位坐标中的区间、亮带已知线性
// 反射亮度 L、测窗像素矩形、仪器实测线性亮度 m 与误差半宽 e。
type Measurement struct {
	ID          string  `json:"id"`
	Window      Rect    `json:"window"`
	BandStart   float64 `json:"band_start"`
	BandEnd     float64 `json:"band_end"`
	Reflectance float64 `json:"reflectance"`
	Value       float64 `json:"value"`
	Error       float64 `json:"error"`
}

// Strip 是一张试条：同一台片材几何（与同规格印样一致的 DPI/LPI/斜角/相位）
// 上的若干次测量。Role 为 "fitting"（拟合试条）或 "heldout"（独立留出试条）。
type Strip struct {
	ID           string        `json:"id"`
	Label        string        `json:"label"`
	Role         string        `json:"role"`
	Sheet        Sheet         `json:"sheet"`
	Measurements []Measurement `json:"measurements"`
}

// ProofSpec 是待评估的另一张同规格印样（原稿物理视条决定送印图）。
// ColorTolerance 为交付允许的最大归一化通道极差（绝对线性色坐标）。
type ProofSpec struct {
	ID             string     `json:"id"`
	Label          string     `json:"label"`
	Input          lens.Input `json:"input"`
	ColorTolerance float64    `json:"color_tolerance"`
}

// Request 是一次校准分析的完整工单。Exclude 列出从拟合集中移除的试条 ID
// （用于“去掉左侧试条”之类的留一实验；留出试条仍参与核对与保留）。
type Request struct {
	Segments       []Segment   `json:"segments"`
	Nominal        float64     `json:"nominal"`
	ColorTolerance float64     `json:"color_tolerance"`
	Strips         []Strip     `json:"strips"`
	Proofs         []ProofSpec `json:"proofs"`
	Exclude        []string    `json:"exclude"`
}

// SegmentRange 是单个分段透过率 τ_k 的可行范围。
type SegmentRange struct {
	ID     string  `json:"id"`
	Label  string  `json:"label"`
	FitMin float64 `json:"fit_min"`
	FitMax float64 `json:"fit_max"`
	Min    float64 `json:"min"`
	Max    float64 `json:"max"`
}

// MeasurementResult 是一条实测的几何系数与核对结果。
type MeasurementResult struct {
	StripID         string     `json:"strip_id"`
	StripLabel      string     `json:"strip_label"`
	Role            string     `json:"role"`
	MeasurementID   string     `json:"measurement_id"`
	Window          Rect       `json:"window"`
	Band            [2]float64 `json:"band"`
	SegmentIDs      []string   `json:"segment_ids"`
	Coefficients    []float64  `json:"coefficients"` // 几何面积系数 a_k（未乘反射亮度）
	Weighted        []float64  `json:"weighted"`     // L·a_k，即亮度对 τ 的系数
	Reflectance     float64    `json:"reflectance"`
	Measured        float64    `json:"measured"`
	Error           float64    `json:"error"`
	ObservedMin     float64    `json:"observed_min"`
	ObservedMax     float64    `json:"observed_max"`
	FitPredMin      float64    `json:"fit_pred_min"`
	FitPredMax      float64    `json:"fit_pred_max"`
	RetainedPredMin float64    `json:"retained_pred_min"`
	RetainedPredMax float64    `json:"retained_pred_max"`
	Compatible      bool       `json:"compatible"`
	Satisfied       bool       `json:"satisfied"`
}

// ViewLightRange 是单个原稿视图对观察线性光的贡献范围（归一前净亮度）。
type ViewLightRange struct {
	Name          string     `json:"name"`
	LinearMin     [3]float64 `json:"linear_min"`
	LinearMax     [3]float64 `json:"linear_max"`
	BrightnessMin float64    `json:"brightness_min"`
	BrightnessMax float64    `json:"brightness_max"`
}

// ProofResult 是一张印样在校准响应集下的传播与交付结论。
type ProofResult struct {
	ID                  string           `json:"id"`
	Label               string           `json:"label"`
	Width               int              `json:"width"`
	Height              int              `json:"height"`
	Status              string           `json:"status"` // deliverable | no_light | ambiguous
	ColorTolerance      float64          `json:"color_tolerance"`
	ColorSpread         float64          `json:"color_spread"`
	TotalLightMin       float64          `json:"total_light_min"`
	TotalLightMax       float64          `json:"total_light_max"`
	TransmittanceMin    float64          `json:"transmittance_min"`
	TransmittanceMax    float64          `json:"transmittance_max"`
	ColorMin            [3]float64       `json:"color_min"`
	ColorMax            [3]float64       `json:"color_max"`
	Views               []ViewLightRange `json:"views"`
	ConfirmablePixels   int              `json:"confirmable_pixels"`
	UnconfirmablePixels int              `json:"unconfirmable_pixels"`
	DarkPixels          int              `json:"dark_pixels"`
	ProofPNG            []byte           `json:"proof_png"`
	NetPNG              []byte           `json:"net_png"`
	ConfirmMapPNG       []byte           `json:"confirm_map_png"`
}

// Report 是校准分析的完整结果。Status 取值：
// deliverable（全部印样可交付确定颜色校样）、no_light（存在无光印样）、
// ambiguous（响应不唯一且影响校样颜色）、conflict（实测证据冲突，无保留响应）。
type Report struct {
	Status           string              `json:"status"`
	Message          string              `json:"message"`
	SegmentIDs       []string            `json:"segment_ids"`
	SegmentLabels    []string            `json:"segment_labels"`
	Segments         []SegmentRange      `json:"segments"`
	FitFeasible      bool                `json:"fit_feasible"`
	RetainedFeasible bool                `json:"retained_feasible"`
	DroppedStrips    []string            `json:"dropped_strips"`
	Conflicts        []string            `json:"conflicts"`
	Measurements     []MeasurementResult `json:"measurements"`
	FeasibleResponse []float64           `json:"feasible_response"`
	Proofs           []ProofResult       `json:"proofs"`
}
