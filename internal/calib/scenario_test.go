package calib

import (
	"context"
	"testing"
)

func dumpReport(t *testing.T, name string, req Request) *Report {
	t.Helper()
	r, err := Analyze(context.Background(), req)
	if err != nil {
		t.Fatalf("%s Analyze 错误: %v", name, err)
	}
	t.Logf("==== %s => status=%s fitFeasible=%v retained=%v", name, r.Status, r.FitFeasible, r.RetainedFeasible)
	for _, s := range r.Segments {
		t.Logf("  seg %-6s %-22s fit=[%.5f,%.5f] retained=[%.5f,%.5f]", s.ID, s.Label, s.FitMin, s.FitMax, s.Min, s.Max)
	}
	for _, m := range r.Measurements {
		t.Logf("  meas %s/%s role=%s w=%v obs=[%.4f,%.4f] fitPred=[%.4f,%.4f] retPred=[%.4f,%.4f] compat=%v",
			m.StripID, m.MeasurementID, m.Role, f6(m.Weighted), m.ObservedMin, m.ObservedMax,
			m.FitPredMin, m.FitPredMax, m.RetainedPredMin, m.RetainedPredMax, m.Compatible)
	}
	for _, p := range r.Proofs {
		t.Logf("  proof %s status=%s spread=%.6f tol=%.3f total=[%.5f,%.5f] tauEff=[%.5f,%.5f] conf=%d unconf=%d dark=%d",
			p.ID, p.Status, p.ColorSpread, p.ColorTolerance, p.TotalLightMin, p.TotalLightMax,
			p.TransmittanceMin, p.TransmittanceMax, p.ConfirmablePixels, p.UnconfirmablePixels, p.DarkPixels)
		t.Logf("    aggColor min=%v max=%v", f3(p.ColorMin), f3(p.ColorMax))
		for _, v := range p.Views {
			t.Logf("    view %-10s linMin=%v linMax=%v bright=[%.5f,%.5f]",
				v.Name, f3(v.LinearMin), f3(v.LinearMax), v.BrightnessMin, v.BrightnessMax)
		}
	}
	if len(r.Conflicts) > 0 {
		t.Logf("  conflicts: %v", r.Conflicts)
	}
	return r
}

func f6(v []float64) []float64 {
	out := make([]float64, len(v))
	for i, x := range v {
		out[i] = round6(x)
	}
	return out
}

func f3(v [3]float64) [3]float64 {
	return [3]float64{round6(v[0]), round6(v[1]), round6(v[2])}
}

func TestScenarioFull(t *testing.T) {
	r := dumpReport(t, "FULL", SampleRequest())
	if r.Status != "deliverable" {
		t.Fatalf("完整工单应交付，实际 %s：%s", r.Status, r.Message)
	}
	if !r.RetainedFeasible {
		t.Fatal("保留可行域应非空")
	}
	// 真值应落在保留范围内。
	truth := sampleTruth
	for _, s := range r.Segments {
		tv := truth[s.ID]
		if tv < s.Min-1e-6 || tv > s.Max+1e-6 {
			t.Fatalf("分段 %s 真值 %.3f 不在保留范围 [%.5f,%.5f]", s.ID, tv, s.Min, s.Max)
		}
	}
	for _, p := range r.Proofs {
		if p.Status != "deliverable" {
			t.Fatalf("印样 %s 应可交付，实际 %s spread=%.5f", p.ID, p.Status, p.ColorSpread)
		}
		if p.TotalLightMin <= 0 {
			t.Fatalf("印样 %s 总光下限应为正", p.ID)
		}
		if len(p.ProofPNG) == 0 || len(p.ConfirmMapPNG) == 0 || len(p.NetPNG) == 0 {
			t.Fatalf("印样 %s 缺少渲染图像", p.ID)
		}
	}
}

func TestScenarioLeaveLeftOut(t *testing.T) {
	r := dumpReport(t, "LEAVE-LEFT-OUT", LeaveLeftOutRequest())
	gray := r.Proofs[0]
	rb := r.Proofs[1]
	if gray.ID != "gray" || rb.ID != "redblue" {
		t.Fatalf("印样顺序异常: %s,%s", gray.ID, rb.ID)
	}
	if gray.Status != "deliverable" {
		t.Fatalf("去掉左侧试条后均匀灰图仍应可确认，实际 %s spread=%.6f", gray.Status, gray.ColorSpread)
	}
	if gray.ColorSpread > 1e-6 {
		t.Fatalf("均匀灰图归一颜色应与 τ 无关，spread=%.9f", gray.ColorSpread)
	}
	if rb.Status != "ambiguous" {
		t.Fatalf("红蓝分两翼印样应因左响应不唯一而无法确认，实际 %s spread=%.6f tol=%.3f", rb.Status, rb.ColorSpread, rb.ColorTolerance)
	}
	if rb.UnconfirmablePixels == 0 {
		t.Fatal("红蓝印样应出现不可确认区域")
	}
	if r.Status != "ambiguous" {
		t.Fatalf("整单状态应为 ambiguous，实际 %s", r.Status)
	}
}

func TestScenarioConflict(t *testing.T) {
	r := dumpReport(t, "CONFLICT", ConflictRequest())
	if r.Status != "conflict" || r.RetainedFeasible {
		t.Fatalf("矛盾证据应导致 conflict，status=%s retained=%v", r.Status, r.RetainedFeasible)
	}
	if len(r.Conflicts) == 0 {
		t.Fatal("应给出冲突诊断")
	}
}

func TestScenarioNoLight(t *testing.T) {
	r := dumpReport(t, "NO-LIGHT", NoLightRequest())
	if r.Status != "no_light" {
		t.Fatalf("零光工单应为 no_light，实际 %s", r.Status)
	}
	if len(r.Proofs) != 1 || r.Proofs[0].Status != "no_light" {
		t.Fatalf("灰图印样应判定 no_light: %+v", r.Proofs)
	}
	for _, s := range r.Segments {
		if s.Max > 1e-6 {
			t.Fatalf("零光约束应把 %s 钉在 0，范围 [%.2e,%.2e]", s.ID, s.Min, s.Max)
		}
	}
}
