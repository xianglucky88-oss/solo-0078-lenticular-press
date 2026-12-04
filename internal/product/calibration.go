package product

import (
	"bytes"
	"fmt"
	"image/png"
	"math"
	"net/http"

	"local/lenticular-press/internal/calib"
	"local/lenticular-press/internal/webkit"
)

const calibrateEndpoint = endpoint + "/calibrate"
const calibrationSampleEndpoint = endpoint + "/calibration-sample"

func calibrate(w http.ResponseWriter, r *http.Request) {
	var in calib.Request
	if e := webkit.Decode(r, &in); e != nil {
		webkit.Problem(w, http.StatusBadRequest, e)
		return
	}
	out, e := calib.Analyze(r.Context(), in)
	if e != nil {
		webkit.Problem(w, http.StatusUnprocessableEntity, e)
		return
	}
	webkit.JSON(w, http.StatusOK, out)
}

func calibrationChecks() map[string]webkit.Check {
	return map[string]webkit.Check{
		// calibration 经生产 HTTP 入口核对题目规定的全部校准场景：
		// 两条左右单侧拟合亮带、一条跨缝照亮左翼+中窗的拟合亮带、
		// 只测左翼+中窗合计与右翼的留出试条；以及去掉左侧试条后的
		// 灰图可确认 / 红蓝两翼不可确认，和冲突、无光两类反馈。
		"calibration": func(p webkit.Probe) error {
			var sampleReq calib.Request
			if e := p.Call("GET", calibrationSampleEndpoint, nil, &sampleReq, 200); e != nil {
				return e
			}
			var full calib.Report
			if e := p.Call("POST", calibrateEndpoint, sampleReq, &full, 200); e != nil {
				return e
			}
			if full.Status != "deliverable" {
				return fmt.Errorf("完整校准应交付确定颜色校样，实际状态 %s：%s", full.Status, full.Message)
			}
			if !full.RetainedFeasible || len(full.FeasibleResponse) != len(full.SegmentIDs) {
				return fmt.Errorf("保留可行响应缺失或维度不符")
			}
			for k, v := range full.FeasibleResponse {
				if v < -1e-9 || v > 1+1e-9 || math.IsNaN(v) {
					return fmt.Errorf("代表响应 τ[%d]=%v 超出 [0,1]", k, v)
				}
			}
			if e := assertCoefficient(full, "fit-left", "m-left", []float64{0, 0, 5.0 / 24}); e != nil {
				return e
			}
			if e := assertCoefficient(full, "fit-right", "m-right", []float64{0, 5.0 / 24, 0}); e != nil {
				return e
			}
			if e := assertCoefficient(full, "fit-cross", "m-cross-lm", []float64{1.0 / 8, 0, 1.0 / 16}); e != nil {
				return e
			}
			if e := assertCoefficient(full, "heldout", "h-left-mid-combo", []float64{5.0 / 24, 0, 5.0 / 24}); e != nil {
				return e
			}
			if e := assertCoefficient(full, "heldout", "h-right", []float64{0, 5.0 / 24, 0}); e != nil {
				return e
			}
			if len(full.Proofs) != 2 {
				return fmt.Errorf("应返回两张印样结果，实际 %d", len(full.Proofs))
			}
			byID := map[string]calib.ProofResult{}
			for _, pr := range full.Proofs {
				byID[pr.ID] = pr
				if pr.Status != "deliverable" {
					return fmt.Errorf("完整工单印样 %s 应可交付，实际 %s（spread=%.4f）", pr.ID, pr.Status, pr.ColorSpread)
				}
				if pr.TotalLightMin <= 0 {
					return fmt.Errorf("印样 %s 全部可行响应总光应大于零", pr.ID)
				}
				if _, e := png.DecodeConfig(bytes.NewReader(pr.ProofPNG)); e != nil {
					return fmt.Errorf("印样 %s 校样 PNG 不可解码：%w", pr.ID, e)
				}
				if _, e := png.DecodeConfig(bytes.NewReader(pr.ConfirmMapPNG)); e != nil {
					return fmt.Errorf("印样 %s 确认图 PNG 不可解码：%w", pr.ID, e)
				}
			}
			if byID["gray"].ColorSpread > 1e-6 {
				return fmt.Errorf("均匀灰图归一颜色不应随响应变化，spread=%.9f", byID["gray"].ColorSpread)
			}

			// 去掉左侧单侧拟合试条：灰图仍可确认，红蓝两翼出现不可确认区域。
			var leave calib.Report
			if e := p.Call("POST", calibrateEndpoint, calib.LeaveLeftOutRequest(), &leave, 200); e != nil {
				return e
			}
			if leave.Status != "ambiguous" {
				return fmt.Errorf("去掉左侧试条后整单应为 ambiguous，实际 %s：%s", leave.Status, leave.Message)
			}
			lp := map[string]calib.ProofResult{}
			for _, pr := range leave.Proofs {
				lp[pr.ID] = pr
			}
			if lp["gray"].Status != "deliverable" || lp["gray"].ColorSpread > 1e-6 {
				return fmt.Errorf("去掉左侧试条后均匀灰图应仍可确认，实际 %s spread=%.9f", lp["gray"].Status, lp["gray"].ColorSpread)
			}
			rb := lp["redblue"]
			if rb.Status != "ambiguous" || rb.UnconfirmablePixels == 0 {
				return fmt.Errorf("红蓝分两翼印样应出现无法确认区域，status=%s unconf=%d spread=%.4f",
					rb.Status, rb.UnconfirmablePixels, rb.ColorSpread)
			}
			if rb.ColorSpread <= rb.ColorTolerance {
				return fmt.Errorf("红蓝印样颜色范围 %.4f 应超出公差 %.4f", rb.ColorSpread, rb.ColorTolerance)
			}

			// 证据冲突反馈。
			var conflict calib.Report
			if e := p.Call("POST", calibrateEndpoint, calib.ConflictRequest(), &conflict, 200); e != nil {
				return e
			}
			if conflict.Status != "conflict" || conflict.RetainedFeasible {
				return fmt.Errorf("矛盾证据应返回 conflict，实际 %s retained=%v", conflict.Status, conflict.RetainedFeasible)
			}
			if len(conflict.Conflicts) == 0 {
				return fmt.Errorf("冲突结果应包含可读诊断")
			}

			// 无光反馈。
			var dark calib.Report
			if e := p.Call("POST", calibrateEndpoint, calib.NoLightRequest(), &dark, 200); e != nil {
				return e
			}
			if dark.Status != "no_light" {
				return fmt.Errorf("零光工单应返回 no_light，实际 %s", dark.Status)
			}
			if len(dark.Proofs) != 1 || dark.Proofs[0].Status != "no_light" || dark.Proofs[0].TotalLightMax > 1e-9 {
				return fmt.Errorf("无光印样结果异常：%+v", dark.Proofs)
			}
			return nil
		},
		// calibration-invalid 校验校准请求的输入边界（未知字段由 Decode 拒绝）。
		"calibration-invalid": func(p webkit.Probe) error {
			bad := calib.SampleRequest()
			bad.Segments = bad.Segments[:1] // 单段跨度不为 1 周期
			return p.Call("POST", calibrateEndpoint, bad, nil, 422)
		},
	}
}

func assertCoefficient(r calib.Report, stripID, measID string, want []float64) error {
	for _, m := range r.Measurements {
		if m.StripID == stripID && m.MeasurementID == measID {
			if len(m.Coefficients) != len(want) {
				return fmt.Errorf("%s/%s 系数维度 %d != %d", stripID, measID, len(m.Coefficients), len(want))
			}
			for k, w := range want {
				if math.Abs(m.Coefficients[k]-w) > 1e-6 {
					return fmt.Errorf("%s/%s 几何系数 %v 与期望 %v 不符（连续坐标面积处理错误）",
						stripID, measID, m.Coefficients, want)
				}
			}
			return nil
		}
	}
	return fmt.Errorf("响应中缺少实测 %s/%s", stripID, measID)
}
