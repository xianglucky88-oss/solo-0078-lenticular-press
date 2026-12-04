package calib

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"

	"local/lenticular-press/internal/lens"
)

// 内置确定性校准工单：同规格新供应商柱镜（600 DPI / 120 LPI = 每柱 5 像素，
// 无斜角，片材相位 0.13 使柱接缝 q=1 从像素 x=4 内部穿过）。
//
// 工单分段在同一连续 q 坐标上循环排列为 中窗[0,1/3)、右翼[1/3,2/3)、
// 左翼[2/3,1)；因此 q=1 的柱接缝把左翼尾段与中窗的下一周期拷贝相接，
// 正好用于“跨缝同时照亮左翼和中窗”的拟合亮带。
const (
	sampleDPI   = 600.0
	sampleLPI   = 120.0
	sampleSlant = 0.0
	samplePhase = 0.13
)

var sampleSegments = []Segment{
	{ID: "mid", Label: "中窗（名义观察位）", Start: 0, End: 1.0 / 3},
	{ID: "right", Label: "右翼", Start: 1.0 / 3, End: 2.0 / 3},
	{ID: "left", Label: "左翼", Start: 2.0 / 3, End: 1},
}

// 生成实测读数所用的“真值”响应（仅用于合成确定性数据；校准流程不读取它）。
var sampleTruth = map[string]float64{"mid": 0.80, "right": 0.58, "left": 0.32}

func sampleSheet() Sheet {
	return Sheet{DPI: sampleDPI, LPI: sampleLPI, Slant: sampleSlant, Phase: samplePhase}
}

func round6(v float64) float64 { return math.Round(v*1e6) / 1e6 }

// synthValue 按与分析完全相同的面积积分计算亮带在真值响应下的线性亮度。
func synthValue(segments []Segment, sheet Sheet, m Measurement) float64 {
	geo := SegmentCoefficients(segments, sheet, m.Window, m.BandStart, m.BandEnd)
	sum := 0.0
	for k, s := range segments {
		sum += m.Reflectance * geo[k] * sampleTruth[s.ID]
	}
	return round6(sum)
}

func mustPNG(img image.Image) []byte {
	var b bytes.Buffer
	if e := png.Encode(&b, img); e != nil {
		panic(e)
	}
	return b.Bytes()
}

// solidViews 生成 3 张同尺寸纯色视图 PNG；颜色为 sRGB 8 位。
func solidViews(w, h int, colors ...color.NRGBA) []lens.View {
	names := []string{"中窗视条", "右翼视条", "左翼视条"}
	views := make([]lens.View, len(colors))
	for i, c := range colors {
		im := image.NewNRGBA(image.Rect(0, 0, w, h))
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				im.SetNRGBA(x, y, c)
			}
		}
		views[i] = lens.View{Name: names[i], PNG: mustPNG(im)}
	}
	return views
}

func sampleProofInput(views []lens.View) lens.Input {
	return lens.Input{
		Views: views, DPI: sampleDPI, LPI: sampleLPI, Slant: sampleSlant,
		Phase: samplePhase, Offset: 0, Observer: 0,
	}
}

func grayProof() ProofSpec {
	views := solidViews(32, 16,
		color.NRGBA{R: 128, G: 128, B: 128, A: 255},
		color.NRGBA{R: 128, G: 128, B: 128, A: 255},
		color.NRGBA{R: 128, G: 128, B: 128, A: 255},
	)
	return ProofSpec{
		ID: "gray", Label: "均匀灰图印样", ColorTolerance: 0.03,
		Input: sampleProofInput(views),
	}
}

func redBlueProof() ProofSpec {
	// 视图槽位 i 的物理视条区间为 [i/3,(i+1)/3)，与分段顺序对齐：
	// i=0 中窗（黑）、i=1 右翼（蓝）、i=2 左翼（红）。
	views := solidViews(32, 16,
		color.NRGBA{R: 0, G: 0, B: 0, A: 255},
		color.NRGBA{R: 0, G: 0, B: 255, A: 255},
		color.NRGBA{R: 255, G: 0, B: 0, A: 255},
	)
	return ProofSpec{
		ID: "redblue", Label: "红蓝分两翼印样",
		// 工单指定的观察颜色误差：完整校准下最大归一通道极差约 0.07；
		// 去掉左侧单侧试条后约 0.42，远在公差之外。
		ColorTolerance: 0.09,
		Input:          sampleProofInput(views),
	}
}

// SampleRequest 返回题目规定的完整校准工单：
// 两张左右单侧拟合亮带、一张跨缝照亮左翼+中窗的拟合亮带，
// 以及一张只测“左翼+中窗合计”和“右翼”的独立留出试条；
// 另附均匀灰图与红蓝分两翼两张同规格印样。
func SampleRequest() Request {
	sheet := sampleSheet()
	leftMeas := Measurement{
		ID: "m-left", Window: Rect{X0: 0, Y0: 4, X1: 6, Y1: 12},
		BandStart: 0.70, BandEnd: 0.95, Reflectance: 1.0, Error: 0.006,
	}
	leftMeas.Value = synthValue(sampleSegments, sheet, leftMeas)
	rightMeas := Measurement{
		ID: "m-right", Window: Rect{X0: 0, Y0: 4, X1: 6, Y1: 12},
		BandStart: 0.36, BandEnd: 0.61, Reflectance: 1.0, Error: 0.006,
	}
	rightMeas.Value = synthValue(sampleSegments, sheet, rightMeas)
	crossMeas := Measurement{
		ID: "m-cross-lm", Window: Rect{X0: 0, Y0: 4, X1: 8, Y1: 12},
		BandStart: 0.90, BandEnd: 1.20, Reflectance: 1.0, Error: 0.008,
	}
	crossMeas.Value = synthValue(sampleSegments, sheet, crossMeas)
	holdLM := Measurement{
		ID: "h-left-mid-combo", Window: Rect{X0: 0, Y0: 4, X1: 8, Y1: 12},
		BandStart: 2.0 / 3, BandEnd: 4.0 / 3, Reflectance: 1.0, Error: 0.010,
	}
	holdLM.Value = synthValue(sampleSegments, sheet, holdLM)
	holdRight := Measurement{
		ID: "h-right", Window: Rect{X0: 0, Y0: 4, X1: 6, Y1: 12},
		BandStart: 0.36, BandEnd: 0.61, Reflectance: 1.0, Error: 0.006,
	}
	holdRight.Value = synthValue(sampleSegments, sheet, holdRight)

	return Request{
		Segments:       append([]Segment(nil), sampleSegments...),
		Nominal:        1.0 / 6,
		ColorTolerance: 0.03,
		Strips: []Strip{
			{ID: "fit-left", Label: "左侧单侧拟合试条（亮带只覆盖左翼）", Role: "fitting", Sheet: sheet, Measurements: []Measurement{leftMeas}},
			{ID: "fit-right", Label: "右侧单侧拟合试条（亮带只覆盖右翼）", Role: "fitting", Sheet: sheet, Measurements: []Measurement{rightMeas}},
			{ID: "fit-cross", Label: "跨柱接缝拟合试条（一条亮带同照左翼与中窗）", Role: "fitting", Sheet: sheet, Measurements: []Measurement{crossMeas}},
			{ID: "heldout", Label: "独立留出试条（左翼+中窗合计，及右翼）", Role: "heldout", Sheet: sheet, Measurements: []Measurement{holdLM, holdRight}},
		},
		Proofs: []ProofSpec{grayProof(), redBlueProof()},
	}
}

// LeaveLeftOutRequest 返回去掉左侧单侧拟合试条后的实验工单
// （留出试条保留），用于核对灰图仍可确认而红蓝两翼印样出现不可确认区域。
func LeaveLeftOutRequest() Request {
	req := SampleRequest()
	req.Exclude = []string{"fit-left"}
	// 留一实验聚焦两张 canonical 印样，保持与完整工单相同的公差。
	return req
}

// ConflictRequest 在完整工单上追加一条与左侧拟合直接矛盾的留出实测，
// 使拟合可行但保留集为空，用于证据冲突反馈。
func ConflictRequest() Request {
	req := SampleRequest()
	bad := Measurement{
		ID: "h-bad-left", Window: Rect{X0: 0, Y0: 4, X1: 6, Y1: 12},
		BandStart: 0.70, BandEnd: 0.95, Reflectance: 1.0,
		Value: 0.20, Error: 0.002, // 几何系数约 0.2083 对应 τ_left≈0.96，与拟合的 ~0.32 冲突
	}
	req.Strips = append(req.Strips, Strip{
		ID: "heldout-conflict", Label: "矛盾留出试条", Role: "heldout",
		Sheet: sampleSheet(), Measurements: []Measurement{bad},
	})
	return req
}

// NoLightRequest 用三条零读数单侧实测把所有分段透过率钉在 0，
// 用于无光反馈。
func NoLightRequest() Request {
	sheet := sampleSheet()
	zero := func(id string, win Rect, b0, b1 float64) Measurement {
		return Measurement{ID: id, Window: win, BandStart: b0, BandEnd: b1, Reflectance: 1, Value: 0, Error: 0}
	}
	req := Request{
		Segments:       append([]Segment(nil), sampleSegments...),
		Nominal:        1.0 / 6,
		ColorTolerance: 0.03,
		Strips: []Strip{
			{ID: "zero-left", Label: "零光左翼试条", Role: "fitting", Sheet: sheet,
				Measurements: []Measurement{zero("z-left", Rect{0, 4, 6, 12}, 0.70, 0.95)}},
			{ID: "zero-right", Label: "零光右翼试条", Role: "fitting", Sheet: sheet,
				Measurements: []Measurement{zero("z-right", Rect{0, 4, 6, 12}, 0.36, 0.61)}},
			{ID: "zero-mid", Label: "零光中窗试条", Role: "fitting", Sheet: sheet,
				Measurements: []Measurement{zero("z-mid", Rect{0, 4, 6, 12}, 0.02, 0.31)}},
		},
		Proofs: []ProofSpec{grayProof()},
	}
	return req
}
