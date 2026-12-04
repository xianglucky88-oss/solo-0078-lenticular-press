package calib

import (
	"testing"

	"local/lenticular-press/internal/lens"
)

func coeffFor(t *testing.T, req Request, stripID, measID string) []float64 {
	t.Helper()
	for _, st := range req.Strips {
		if st.ID != stripID {
			continue
		}
		for _, m := range st.Measurements {
			if m.ID == measID {
				return SegmentCoefficients(req.Segments, st.Sheet, m.Window, m.BandStart, m.BandEnd)
			}
		}
	}
	t.Fatalf("未找到 %s/%s", stripID, measID)
	return nil
}

// 题目规定的四条试条几何必须给出精确的面积系数（含像素内切分与跨缝延续）。
func TestRequiredStripGeometry(t *testing.T) {
	req := SampleRequest()
	// 顺序：mid 中窗, right 右翼, left 左翼。
	cLeft := coeffFor(t, req, "fit-left", "m-left")
	if !approx(cLeft[0], 0, 1e-12) || !approx(cLeft[1], 0, 1e-12) || !approx(cLeft[2], 5.0/24, 1e-9) {
		t.Fatalf("左侧单侧亮带系数异常: %v（期望 left=5/24）", cLeft)
	}
	cRight := coeffFor(t, req, "fit-right", "m-right")
	if !approx(cRight[0], 0, 1e-12) || !approx(cRight[1], 5.0/24, 1e-9) || !approx(cRight[2], 0, 1e-12) {
		t.Fatalf("右侧单侧亮带系数异常: %v（期望 right=5/24）", cRight)
	}
	cCross := coeffFor(t, req, "fit-cross", "m-cross-lm")
	if !approx(cCross[0], 1.0/8, 1e-9) || !approx(cCross[1], 0, 1e-12) || !approx(cCross[2], 1.0/16, 1e-9) {
		t.Fatalf("跨缝左翼+中窗亮带系数异常: %v（期望 mid=1/8, left=1/16）", cCross)
	}
	cLM := coeffFor(t, req, "heldout", "h-left-mid-combo")
	if !approx(cLM[0], 5.0/24, 1e-9) || !approx(cLM[1], 0, 1e-12) || !approx(cLM[2], 5.0/24, 1e-9) {
		t.Fatalf("留出左翼+中窗合计系数异常: %v（期望 mid=left=5/24, right=0）", cLM)
	}
	cHR := coeffFor(t, req, "heldout", "h-right")
	if !approx(cHR[1], 5.0/24, 1e-9) || cHR[0] != 0 || cHR[2] != 0 {
		t.Fatalf("留出右翼系数异常: %v", cHR)
	}
}

// 柱接缝 q=1 必须从像素 x=4 内部穿过，该像素被接缝分成两个连续坐标部分，
// 两部分分别属于左翼尾段与中窗拷贝——不得把同一像素的两部分当成重合。
func TestSeamCutsPixel(t *testing.T) {
	sheet := sampleSheet()
	mass := PixelSegmentMass(sampleSegments, sheet, 4, 0)
	if mass[0] <= 1e-6 || mass[2] <= 1e-6 {
		t.Fatalf("接缝像素 x=4 应同时含中窗与左翼面积: %v", mass)
	}
	sum := 0.0
	for _, v := range mass {
		sum += v
	}
	if !approx(sum, 1, 1e-9) {
		t.Fatalf("分段面积和应守恒为 1，实际 %.12f", sum)
	}
	low, a, b := pixelPhase(sheet, 4, 0)
	if !(low < 1 && low+a+b > 1) {
		t.Fatalf("像素 x=4 的相位跨度 [%.6f,%.6f] 未跨过接缝 q=1", low, low+a+b)
	}
}

// 联合视条×分段面积在“分段与视条分区对齐”时必须退化为分段质量，
// 且对任意像素与 lens.coverage 的视图权重一致（Σ_k g[i][k] = w_i）。
func TestJointMatchesLensCoverage(t *testing.T) {
	req := SampleRequest()
	proof := req.Proofs[1].Input // redblue，网格与试条同规格
	sheet := Sheet{DPI: proof.DPI, LPI: proof.LPI, Slant: proof.Slant, Phase: proof.Phase}
	for _, xy := range [][2]int{{0, 0}, {3, 5}, {4, 0}, {5, 7}, {9, 2}, {13, 11}} {
		x, y := xy[0], xy[1]
		g := JointViewSegment(3, sheet, x, y, req.Segments)
		cov := lens.CoverageWeights(proof, x, y, 0)
		for i := 0; i < 3; i++ {
			sumK := 0.0
			for k := range g[i] {
				sumK += g[i][k]
			}
			if !approx(sumK, cov[i], 1e-9) {
				t.Fatalf("像素 (%d,%d) 视图 %d 联合面积和 %.9f != lens coverage %.9f", x, y, i, sumK, cov[i])
			}
		}
		total := 0.0
		for i := range g {
			for k := range g[i] {
				total += g[i][k]
			}
		}
		if !approx(total, 1, 1e-9) {
			t.Fatalf("像素 (%d,%d) 联合面积总和 %.12f != 1", x, y, total)
		}
	}
}

func TestIntervalMassSubPixel(t *testing.T) {
	// 单位斜率像素 a=1、b=0：质量等于区间重叠长度。
	low, a, b := 0.0, 1.0, 0.0
	if v := intervalMass(low, a, b, 0.25, 0.75); !approx(v, 0.5, 1e-12) {
		t.Fatalf("线性 CDF 质量错误: %v", v)
	}
	if v := intervalMass(low, a, b, -0.5, 0.25); !approx(v, 0.25, 1e-12) {
		t.Fatalf("越界截断质量错误: %v", v)
	}
	// 斜角像素 a=b=1（极端）：u+v 为三角分布，[0.5,1.5] 的质量为 0.875-0.125=0.75。
	v := intervalMass(0, 1, 1, 0.5, 1.5)
	if !approx(v, 0.75, 1e-12) {
		t.Fatalf("斜向像素区间质量异常: %v", v)
	}
}
