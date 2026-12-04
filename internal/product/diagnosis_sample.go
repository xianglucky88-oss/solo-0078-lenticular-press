package product

import "local/lenticular-press/internal/diagnosis"

// DiagnosisSampleForTest 返回诊断样例工单，供调试命令与检查复用。
func DiagnosisSampleForTest() diagnosis.Input { return diagnosisSample() }

// diagnosisSample 是一张平直竖柱试条的确定性工单。
// 尺量已确认打印缩小（真比例 0.992）；A、B 两个相距 119.6mm 的测点读到近乎相同的相位，
// 二者其实相差恰好一整圈；C 点在 64mm 处刚跨过零接缝。
func diagnosisSample() diagnosis.Input {
	return diagnosis.Input{
		DPI:            600,
		LPI:            100,
		RulerTolerance: 0.02,
		Ruler: []diagnosis.RulerPoint{
			{Label: "R0", PixelX: 0, Measured: 0},
			{Label: "R1", PixelX: 300, Measured: 12.5984},
			{Label: "R2", PixelX: 600, Measured: 25.1968},
			{Label: "R3", PixelX: 900, Measured: 37.7952},
			{Label: "R4", PixelX: 1200, Measured: 50.3936},
		},
		Phases: []diagnosis.PhasePoint{
			{Label: "A 远端左", SheetMM: 20, Measured: 0.37, Tol: 0.03},
			{Label: "D 中间点", SheetMM: 40, Measured: 0.202762, Tol: 0.03},
			{Label: "C 跨零处", SheetMM: 64, Measured: 0.002076, Tol: 0.03},
			{Label: "E 中间点", SheetMM: 95, Measured: 0.742858, Tol: 0.03},
			{Label: "B 远端右", SheetMM: 139.6, Measured: 0.369917, Tol: 0.03},
		},
		Scale: diagnosis.Bound{
			SearchMin: 0.980, SearchMax: 1.000,
			PassMin: 0.995, PassMax: 1.000,
		},
		PitchMM: diagnosis.Bound{
			SearchMin: 0.248, SearchMax: 0.258,
			PassMin: 0.2535, PassMax: 0.2545,
		},
		ReuseSheet: true,
	}
}
