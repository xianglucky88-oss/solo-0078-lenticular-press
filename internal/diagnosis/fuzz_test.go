package diagnosis

import (
	"math"
	"math/rand"
	"testing"
)

// 随机化交叉验证 beatIntervals 的两条性质：
//  1. 报出区间内任意拍频都通过精确圆弧判定（不虚报）；
//  2. 精确可行的拍频要么落在区间内，要么与某区间端点只隔一个网格步长（不漏掉有宽度的可行段）。
func TestBeatIntervalsMatchExactPredicate(t *testing.T) {
	rng := rand.New(rand.NewSource(20261204))
	for trial := 0; trial < 60; trial++ {
		in := randomInput(rng)
		if err := validate(in); err != nil {
			t.Fatalf("随机工单校验失败：%v", err)
		}
		z := solver{
			in:             in,
			nominalPitchMM: mmPerInch / in.DPI * (in.DPI / in.LPI),
			nominalLensMM:  mmPerInch / in.LPI,
		}
		scaleRange := z.rulerScaleInterval()
		if scaleRange.hi < scaleRange.lo {
			continue
		}
		p0 := z.nominalPitchMM
		bSpan := (1/in.PitchMM.SearchMin - 1/(p0*scaleRange.lo)) -
			(1/in.PitchMM.SearchMax - 1/(p0*scaleRange.hi))
		gridStep := bSpan / 240
		for gi := 0; gi < 6; gi++ {
			s := scaleRange.lo + (scaleRange.hi-scaleRange.lo)*rng.Float64()
			if math.IsNaN(s) {
				t.Fatalf("出现 NaN 比例")
			}
			states := z.beatIntervals(s)
			for pj := 0; pj < 120; pj++ {
				P := in.PitchMM.SearchMin + (in.PitchMM.SearchMax-in.PitchMM.SearchMin)*rng.Float64()
				b := z.beatPerMM(s, P)
				exact := len(z.feasibleOffset(s, P)) > 0
				distance, inside := nearestBeat(states, b)
				if inside && !exact {
					t.Fatalf("trial %d 虚报：s=%.6f P=%.6f 被并入区间但精确判定不可行", trial, s, P)
				}
				if exact && !inside && distance > 2*gridStep {
					t.Fatalf("trial %d 漏解：s=%.6f P=%.6f 可行但距区间 %.2e（网格 %.2e）",
						trial, s, P, distance, gridStep)
				}
			}
		}
	}
}

// nearestBeat 返回 b 到最近拍频区间的距离，以及是否已落在某区间内。
func nearestBeat(states []bState, b float64) (float64, bool) {
	best := math.Inf(1)
	for _, st := range states {
		switch {
		case b >= st.b.lo && b <= st.b.hi:
			return 0, true
		case b < st.b.lo:
			best = math.Min(best, st.b.lo-b)
		default:
			best = math.Min(best, b-st.b.hi)
		}
	}
	return best, false
}

func randomInput(rng *rand.Rand) Input {
	dpi := []float64{300, 600, 1200}[rng.Intn(3)]
	lpi := []float64{75, 100, 150}[rng.Intn(3)]
	trueS := 0.985 + rng.Float64()*0.02
	trueP := 25.4/lpi * (0.985 + rng.Float64()*0.03)
	phi := rng.Float64()
	tolR := 0.01 + rng.Float64()*0.03
	tolPh := 0.02 + rng.Float64()*0.03

	nRuler := 2 + rng.Intn(4)
	ruler := []RulerPoint{{Label: "R0", PixelX: 0, Measured: 0}}
	for i := 1; i < nRuler; i++ {
		dx := float64(120 * i)
		nominal := dx * 25.4 / dpi
		ruler = append(ruler, RulerPoint{
			Label: string(rune('0' + i)), PixelX: dx,
			Measured: nominal*trueS + (rng.Float64()*2-1)*tolR*0.8,
		})
	}

	nPhase := 2 + rng.Intn(4)
	phases := make([]PhasePoint, 0, nPhase)
	p0 := 25.4 / dpi * (dpi / lpi)
	beat := 1/trueP - 1/(p0*trueS)
	prevX := 0.0
	for i := 0; i < nPhase; i++ {
		x := prevX + 15 + rng.Float64()*60
		prevX = x
		// 在容差带内加入小幅测量噪声，避免退化为零宽度可行缝。
		m := phi + beat*x + (rng.Float64()*2-1)*tolPh*0.5
		m = m - math.Floor(m)
		phases = append(phases, PhasePoint{
			Label: string(rune('A' + i)), SheetMM: x, Measured: m, Tol: tolPh,
		})
	}
	return Input{
		DPI: dpi, LPI: lpi, RulerTolerance: tolR, Ruler: ruler, Phases: phases,
		Scale:   Bound{SearchMin: 0.97, SearchMax: 1.01, PassMin: 0.995, PassMax: 1.0},
		PitchMM: Bound{SearchMin: trueP * 0.97, SearchMax: trueP * 1.03, PassMin: trueP * 0.999, PassMax: trueP * 1.001},
	}
}
