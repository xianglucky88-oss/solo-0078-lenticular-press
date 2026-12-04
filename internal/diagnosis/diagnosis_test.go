package diagnosis

import (
	"math"
	"testing"
)

func TestWrapDistanceSeam(t *testing.T) {
	cases := []struct{ a, b, want float64 }{
		{0.01, 0.99, 0.02},
		{0.99, 0.01, -0.02},
		{0.4, 0.6, -0.2},
		{0.0, 0.0, 0},
	}
	for _, c := range cases {
		if got := wrapDistance(c.a, c.b); math.Abs(got-c.want) > 1e-12 {
			t.Errorf("wrapDistance(%v,%v)=%v want %v", c.a, c.b, got, c.want)
		}
	}
}

func TestArcIntervalsCrossesSeam(t *testing.T) {
	// 中心 0.02、半径 0.05 的弧跨过零接缝，应拆成 [0,0.07] 与 [0.97,1) 两段。
	arcs := arcIntervals(0.02, 0.05)
	if len(arcs) != 2 {
		t.Fatalf("跨接缝弧应拆成两段，得到 %d 段：%v", len(arcs), arcs)
	}
	joined := arcs[0].hi - arcs[0].lo + arcs[1].hi - arcs[1].lo
	if math.Abs(joined-0.10) > 1e-12 {
		t.Errorf("跨接缝弧总宽应为 0.10，得到 %v", joined)
	}
}

func TestDiagnoseRecoversTruthAndWholeTurns(t *testing.T) {
	in := sampleInput()
	report, err := Diagnose(in)
	if err != nil {
		t.Fatalf("诊断返回错误：%v", err)
	}
	if report.Verdict != "adjust_both" {
		t.Errorf("应唯一建议两项都改，得到 %s", report.Verdict)
	}
	if len(report.Categories) != 1 {
		t.Fatalf("应只保留一个类别，得到 %d 个", len(report.Categories))
	}
	params := report.Categories[0].Params
	if math.Abs(params.Scale-0.992) > 0.001 {
		t.Errorf("比例推断偏离真值：%v", params.Scale)
	}
	if math.Abs(params.PitchMM-0.2525) > 0.0005 {
		t.Errorf("柱距推断偏离真值：%v", params.PitchMM)
	}
	// 定位尺全部回算合格。
	for _, row := range params.Ruler {
		if !row.Within {
			t.Errorf("定位尺 %s 回放超差", row.Label)
		}
	}
	// B 远距同相必须补整圈；所有相位残差在容差内。
	sawWholeTurn := false
	for _, row := range params.Phases {
		if math.Abs(row.ResidualTurns) > row.ToleranceTurns {
			t.Errorf("相位 %s 残差超差：%v", row.Label, row.ResidualTurns)
		}
		if row.WholeTurns != 0 {
			sawWholeTurn = true
		}
	}
	if !sawWholeTurn {
		t.Error("远距同相测点应出现整圈修正")
	}
}

func TestIncompatibleReadingIsConflict(t *testing.T) {
	in := sampleInput()
	in.Phases[2].Measured = 0.55 // 与其余证据不相容
	report, err := Diagnose(in)
	if err != nil {
		t.Fatalf("诊断返回错误：%v", err)
	}
	if report.Verdict != "evidence_conflict" || len(report.Categories) != 0 {
		t.Errorf("不相容读数应判证据冲突，得到 %s / %d 类", report.Verdict, len(report.Categories))
	}
}

func TestSingleCategoryRecommendations(t *testing.T) {
	cases := []struct {
		name                          string
		sPassLo, sPassHi              float64
		pPassLo, pPassHi              float64
		want                          string
	}{
		{"两项都合格", 0.990, 0.995, 0.2520, 0.2530, "both_pass"},
		{"仅调打印", 0.995, 1.000, 0.2520, 0.2530, "adjust_print"},
		{"仅换片材", 0.990, 0.995, 0.2540, 0.2550, "replace_lens"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			in := sampleInput()
			in.Scale.PassMin, in.Scale.PassMax = c.sPassLo, c.sPassHi
			in.PitchMM.PassMin, in.PitchMM.PassMax = c.pPassLo, c.pPassHi
			report, err := Diagnose(in)
			if err != nil {
				t.Fatalf("诊断返回错误：%v", err)
			}
			if report.Verdict != c.want || len(report.Categories) != 1 {
				t.Errorf("应唯一给出 %s，得到 %s / %d 类", c.want, report.Verdict, len(report.Categories))
			}
		})
	}
}

func TestAdjustBothDetectedOnEitherSideOfPassBand(t *testing.T) {
	in := sampleInput()
	// 真值 s≈0.992、P≈0.2525；把两个合格带架在真值上方，使可行点落在合格带左下侧。
	in.Scale.PassMin, in.Scale.PassMax = 0.995, 0.998
	in.PitchMM.PassMin, in.PitchMM.PassMax = 0.2540, 0.2560
	report, err := Diagnose(in)
	if err != nil {
		t.Fatalf("诊断返回错误：%v", err)
	}
	if report.Verdict != "adjust_both" {
		t.Errorf("可行点在合格带外侧时应建议两项都改，得到 %s", report.Verdict)
	}
}

func TestInconclusiveWhenTwoCategoriesFeasible(t *testing.T) {
	in := sampleInput()
	// 让合格带同时覆盖两个可行类别，制造多类别并存。
	in.Scale.PassMin, in.Scale.PassMax = 0.9920, 1.0
	in.PitchMM.PassMin, in.PitchMM.PassMax = 0.2525, 0.258
	report, err := Diagnose(in)
	if err != nil {
		t.Fatalf("诊断返回错误：%v", err)
	}
	if report.Verdict != "inconclusive" || len(report.Categories) < 2 {
		t.Errorf("多类别时应给待查，得到 %s / %d 类", report.Verdict, len(report.Categories))
	}
}

func TestRulerAloneConflict(t *testing.T) {
	in := sampleInput()
	// 把搜索范围收窄到尺量无法支撑的区间。
	in.Scale.SearchMin, in.Scale.SearchMax = 0.900, 0.910
	in.Scale.PassMin, in.Scale.PassMax = 0.900, 0.910
	report, err := Diagnose(in)
	if err != nil {
		t.Fatalf("诊断返回错误：%v", err)
	}
	if report.Verdict != "evidence_conflict" {
		t.Errorf("定位尺无法解释时应判冲突，得到 %s", report.Verdict)
	}
}

func TestValidateRejectsBadInput(t *testing.T) {
	in := sampleInput()
	in.Phases = in.Phases[:1]
	if _, err := Diagnose(in); err == nil {
		t.Error("相位测点少于两个应被拒绝")
	}
	in = sampleInput()
	in.Phases[0].Tol = 0.6
	if _, err := Diagnose(in); err == nil {
		t.Error("相位容差超出 [0,0.5) 应被拒绝")
	}
	in = sampleInput()
	in.PitchMM.PassMin = in.PitchMM.SearchMin - 0.01
	if _, err := Diagnose(in); err == nil {
		t.Error("合格范围超出搜索范围应被拒绝")
	}
}

// sampleInput 与产品层内置试条保持同一组确定性实测。
func sampleInput() Input {
	return Input{
		DPI: 600, LPI: 100, RulerTolerance: 0.02,
		Ruler: []RulerPoint{
			{Label: "R0", PixelX: 0, Measured: 0},
			{Label: "R1", PixelX: 300, Measured: 12.5984},
			{Label: "R2", PixelX: 600, Measured: 25.1968},
			{Label: "R3", PixelX: 900, Measured: 37.7952},
			{Label: "R4", PixelX: 1200, Measured: 50.3936},
		},
		Phases: []PhasePoint{
			{Label: "A", SheetMM: 20, Measured: 0.37, Tol: 0.03},
			{Label: "D", SheetMM: 40, Measured: 0.202762, Tol: 0.03},
			{Label: "C", SheetMM: 64, Measured: 0.002076, Tol: 0.03},
			{Label: "E", SheetMM: 95, Measured: 0.742858, Tol: 0.03},
			{Label: "B", SheetMM: 139.6, Measured: 0.369917, Tol: 0.03},
		},
		Scale:   Bound{SearchMin: 0.980, SearchMax: 1.000, PassMin: 0.995, PassMax: 1.000},
		PitchMM: Bound{SearchMin: 0.248, SearchMax: 0.258, PassMin: 0.2535, PassMax: 0.2545},
	}
}
