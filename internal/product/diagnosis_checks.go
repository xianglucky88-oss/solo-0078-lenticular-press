package product

import (
	"fmt"
	"math"

	"local/lenticular-press/internal/diagnosis"
	"local/lenticular-press/internal/webkit"
)

func diagnosisChecks() map[string]webkit.Check {
	call := func(p webkit.Probe, in diagnosis.Input) (diagnosis.Report, error) {
		var r diagnosis.Report
		e := p.Call("POST", diagnosisEndpoint, in, &r, 200)
		return r, e
	}
	return map[string]webkit.Check{
		"diagnosis-vertical-only": func(p webkit.Probe) error {
			// 诊断只面向平直竖柱，报告须显式声明，并且诊断期间沿用原印张与校样。
			r, e := call(p, diagnosisSample())
			if e != nil {
				return e
			}
			if !r.SlantOnly || !r.ReuseOriginal {
				return fmt.Errorf("诊断须限定平直竖柱并沿用原印张与校样")
			}
			if r.Verdict == "evidence_conflict" || r.Verdict == "" {
				return fmt.Errorf("真实试条不应判为证据冲突")
			}
			return nil
		},
		"diagnosis-joint-inference": func(p webkit.Probe) error {
			in := diagnosisSample()
			r, e := call(p, in)
			if e != nil {
				return e
			}
			if r.ScaleFeasible == nil || r.PitchFeasible == nil {
				return fmt.Errorf("应给出比例与柱距的可行推断范围")
			}
			// 尺量确认打印缩小：可行比例应整体低于 0.995 合格带。
			if r.ScaleFeasible.Max >= in.Scale.PassMin {
				return fmt.Errorf("尺量已确认缩小，可行比例不应进入合格带")
			}
			if math.Abs(r.NominalPitchMM-0.254) > 1e-9 {
				return fmt.Errorf("名义打印周期计算错误")
			}
			if len(r.Categories) == 0 {
				return fmt.Errorf("真实试条至少应保留一个纠偏类别")
			}
			// 每个保留类别都要能回算到全部原测点且全部在容差内。
			for _, cat := range r.Categories {
				for _, row := range cat.Params.Ruler {
					if !row.Within {
						return fmt.Errorf("类别 %s 的定位尺回放超差：%s", cat.Code, row.Label)
					}
				}
				for _, row := range cat.Params.Phases {
					if !row.Within {
						return fmt.Errorf("类别 %s 的相位回放超差：%s", cat.Code, row.Label)
					}
				}
			}
			return nil
		},
		"diagnosis-whole-turns": func(p webkit.Probe) error {
			// A、B 相距很远却读到相近相位：二者必须相差整圈，残差须在容差内。
			r, e := call(p, diagnosisSample())
			if e != nil {
				return e
			}
			cat := r.Categories[0]
			var a, b diagnosis.PhaseRow
			for _, row := range cat.Params.Phases {
				switch row.Label {
				case "A 远端左":
					a = row
				case "B 远端右":
					b = row
				}
			}
			if math.Abs(a.MeasuredTurns-b.MeasuredTurns) > 0.01 {
				return fmt.Errorf("A、B 实测相位应近乎相同")
			}
			if b.WholeTurns == 0 {
				return fmt.Errorf("远距同相点必须允许相差整圈")
			}
			if math.Abs(b.ResidualTurns) > b.ToleranceTurns {
				return fmt.Errorf("整圈接缝处理与残差不正确")
			}
			// 展开后的实测（读数加整圈）必须等于预测相位，验证整圈可回算。
			rebuilt := mod1(b.UnwrappedTurns + b.ResidualTurns)
			if math.Abs(rebuilt-b.PredictedTurns) > 1e-9 {
				return fmt.Errorf("整圈展开无法回算到原预测相位")
			}
			return nil
		},
		"diagnosis-zero-crossing": func(p webkit.Probe) error {
			// C 点读数 0.002076 刚跨过零接缝，必须能被正确容纳。
			r, e := call(p, diagnosisSample())
			if e != nil {
				return e
			}
			cat := r.Categories[0]
			for _, row := range cat.Params.Phases {
				if row.Label == "C 跨零处" {
					if !row.Within {
						return fmt.Errorf("跨零接缝读数应被判为合格")
					}
					if math.Abs(row.ResidualTurns) > row.ToleranceTurns {
						return fmt.Errorf("跨零残差超差")
					}
					return nil
				}
			}
			return fmt.Errorf("缺少跨零测点 C")
		},
		"diagnosis-evidence-conflict": func(p webkit.Probe) error {
			// 把第三处测量改成与其余证据不相容的值（0.55），所有组合都应解释不了。
			in := diagnosisSample()
			good, e := call(p, in)
			if e != nil || good.Verdict == "evidence_conflict" {
				return fmt.Errorf("改动前不应是证据冲突")
			}
			in.Phases[2].Measured = 0.55
			r, e := call(p, in)
			if e != nil {
				return e
			}
			if r.Verdict != "evidence_conflict" || len(r.Categories) != 0 {
				return fmt.Errorf("不相容读数必须判为证据冲突，实际：%s", r.Verdict)
			}
			return nil
		},
		"diagnosis-invalid": func(p webkit.Probe) error {
			in := diagnosisSample()
			in.Phases = in.Phases[:1] // 少于两个相位测点
			return p.Call("POST", diagnosisEndpoint, in, nil, 422)
		},
	}
}

// mod1 把任意相位折回 [0,1)。
func mod1(v float64) float64 {
	v = math.Mod(v, 1)
	if v < 0 {
		v += 1
	}
	return v
}
