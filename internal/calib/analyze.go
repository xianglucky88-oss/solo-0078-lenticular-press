package calib

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"

	"local/lenticular-press/internal/lens"
)

const lightEps = 1e-9

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

// cleanNonNeg 消除单纯形数值残差造成的 -0/微小负值（物理量均非负）。
func cleanNonNeg(v float64) float64 {
	if math.Abs(v) < 1e-9 {
		return 0
	}
	return math.Max(0, v)
}

// clean01 把理论上在 [0,1] 的范围端点夹回区间并清除残差。
func clean01(v float64) float64 {
	if math.Abs(v) < 1e-9 {
		return 0
	}
	if math.Abs(v-1) < 1e-9 {
		return 1
	}
	return clamp01(v)
}

type descriptor struct {
	result MeasurementResult
	w      []float64 // L·a_k：实测亮度对各分段 τ 的线性系数
	rows   []lpRow
	role   string
}

// Analyze 执行完整校准：拟合试条求可行范围 → 留出试条核对并保留满足全部
// 实测的响应 → 对每张同规格印样传播线性光与归一颜色范围并给出交付结论。
func Analyze(ctx context.Context, req Request) (*Report, error) {
	if err := validateRequest(req); err != nil {
		return nil, err
	}
	nK := len(req.Segments)
	segIDs := make([]string, nK)
	segLabels := make([]string, nK)
	for k, s := range req.Segments {
		segIDs[k] = s.ID
		segLabels[k] = s.Label
	}

	excluded := map[string]bool{}
	for _, id := range req.Exclude {
		excluded[id] = true
	}
	var dropped []string
	var descs []*descriptor
	for _, st := range req.Strips {
		if excluded[st.ID] {
			dropped = append(dropped, st.ID)
			continue
		}
		for _, m := range st.Measurements {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			geo := SegmentCoefficients(req.Segments, st.Sheet, m.Window, m.BandStart, m.BandEnd)
			w := make([]float64, nK)
			for k := range geo {
				w[k] = m.Reflectance * geo[k]
			}
			obsLo := m.Value - m.Error
			obsHi := m.Value + m.Error
			rows := []lpRow{
				{a: append([]float64(nil), w...), b: obsHi},
				{a: negSlice(w), b: -obsLo},
			}
			d := &descriptor{
				w:    w,
				rows: rows,
				role: st.Role,
				result: MeasurementResult{
					StripID:       st.ID,
					StripLabel:    st.Label,
					Role:          st.Role,
					MeasurementID: m.ID,
					Window:        m.Window,
					Band:          [2]float64{m.BandStart, m.BandEnd},
					SegmentIDs:    append([]string(nil), segIDs...),
					Coefficients:  geo,
					Weighted:      append([]float64(nil), w...),
					Reflectance:   m.Reflectance,
					Measured:      m.Value,
					Error:         m.Error,
					ObservedMin:   obsLo,
					ObservedMax:   obsHi,
				},
			}
			descs = append(descs, d)
		}
	}

	box := boxRows(nK)
	fitRows := append(rowsOf(descs, "fitting"), box...)
	allRows := append(rowsOf(descs, ""), box...)

	rep := &Report{
		SegmentIDs:    segIDs,
		SegmentLabels: segLabels,
		DroppedStrips: dropped,
		Segments:      make([]SegmentRange, nK),
	}
	for k, s := range req.Segments {
		rep.Segments[k] = SegmentRange{ID: s.ID, Label: s.Label}
	}

	_, _, fitStatus := solveMin(make([]float64, nK), fitRows)
	rep.FitFeasible = fitStatus == lpOptimal
	if rep.FitFeasible {
		for k := 0; k < nK; k++ {
			e := unitObj(nK, k)
			lo, hi, ok := linearRange(e, fitRows)
			if ok {
				rep.Segments[k].FitMin = clean01(lo)
				rep.Segments[k].FitMax = clean01(hi)
			}
		}
		for _, d := range descs {
			lo, hi, ok := linearRange(d.w, fitRows)
			if ok {
				d.result.FitPredMin = lo
				d.result.FitPredMax = hi
			}
			if d.role == "heldout" {
				d.result.Compatible = rep.FitFeasible &&
					d.result.FitPredMax >= d.result.ObservedMin-1e-9 &&
					d.result.FitPredMin <= d.result.ObservedMax+1e-9
			}
		}
	}

	_, _, retStatus := solveMin(make([]float64, nK), allRows)
	rep.RetainedFeasible = retStatus == lpOptimal

	if !rep.FitFeasible {
		rep.Status = "conflict"
		rep.Conflicts = append(rep.Conflicts, "拟合试条的实测误差区间与分段透过率 0≤τ≤1 不相容，拟合可行域为空")
		rep.Message = "证据冲突：仅拟合试条已无法找到满足全部实测的响应，请核对亮带相位、测窗位置或实测误差。"
		attachResults(rep, descs, nil, false)
		return rep, nil
	}
	if !rep.RetainedFeasible {
		rep.Status = "conflict"
		rep.Conflicts = conflictDiagnostics(descs, fitRows, box, nK)
		rep.Message = "证据冲突：留出试条核对后不存在同时满足拟合与留出实测的响应；" + strings.Join(rep.Conflicts, "；")
		attachResults(rep, descs, fitRows, false)
		return rep, nil
	}

	// 保留响应集上的分段范围与每条实测的预测范围。
	for k := 0; k < nK; k++ {
		lo, hi, ok := linearRange(unitObj(nK, k), allRows)
		if ok {
			rep.Segments[k].Min = clean01(lo)
			rep.Segments[k].Max = clean01(hi)
		}
	}
	tauStar, _ := feasiblePoint(nK, allRows)
	rep.FeasibleResponse = tauStar
	for _, d := range descs {
		lo, hi, ok := linearRange(d.w, allRows)
		if ok {
			d.result.RetainedPredMin = lo
			d.result.RetainedPredMax = hi
		}
		d.result.Satisfied = true
		if d.role == "heldout" {
			d.result.Compatible = true
		}
	}
	attachResults(rep, descs, allRows, true)

	for _, p := range req.Proofs {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		pr, err := evaluateProof(p, req, allRows, tauStar)
		if err != nil {
			return nil, fmt.Errorf("印样 %s：%w", p.ID, err)
		}
		rep.Proofs = append(rep.Proofs, pr)
	}

	rep.Status, rep.Message = summarize(rep.Proofs)
	return rep, nil
}

func attachResults(rep *Report, descs []*descriptor, _ []lpRow, _ bool) {
	rep.Measurements = make([]MeasurementResult, 0, len(descs))
	for _, d := range descs {
		rep.Measurements = append(rep.Measurements, d.result)
	}
}

func summarize(proofs []ProofResult) (string, string) {
	deliverable, noLight, ambiguous := 0, 0, 0
	for _, p := range proofs {
		switch p.Status {
		case "deliverable":
			deliverable++
		case "no_light":
			noLight++
		case "ambiguous":
			ambiguous++
		}
	}
	if noLight > 0 {
		return "no_light", fmt.Sprintf("有 %d 张印样在全部仍可行响应下总光为零，无法形成观察校样（无光反馈）。", noLight)
	}
	if ambiguous > 0 {
		return "ambiguous", fmt.Sprintf("有 %d 张印样的响应不唯一且归一颜色范围超出指定误差，不能交付确定颜色校样；请补充单侧/区分性试条。", ambiguous)
	}
	return "deliverable", fmt.Sprintf("全部 %d 张印样在所有保留响应下总光为正且颜色范围在误差内，可交付有确定颜色的观察校样。", deliverable)
}

func rowsOf(descs []*descriptor, role string) []lpRow {
	var out []lpRow
	for _, d := range descs {
		if role != "" && d.role != role {
			continue
		}
		out = append(out, d.rows...)
	}
	return out
}

func boxRows(n int) []lpRow {
	rows := make([]lpRow, 0, 2*n)
	for k := 0; k < n; k++ {
		up := make([]float64, n)
		up[k] = 1
		rows = append(rows, lpRow{a: up, b: 1})
		lo := make([]float64, n)
		lo[k] = -1
		rows = append(rows, lpRow{a: lo, b: 0})
	}
	return rows
}

func unitObj(n, k int) []float64 {
	c := make([]float64, n)
	c[k] = 1
	return c
}

func negSlice(v []float64) []float64 {
	out := make([]float64, len(v))
	for i := range v {
		out[i] = -v[i]
	}
	return out
}

// conflictDiagnostics 逐条累加留出实测，定位使保留可行域变空的证据。
func conflictDiagnostics(descs []*descriptor, fitRows []lpRow, box []lpRow, nK int) []string {
	var notes []string
	work := append([]lpRow(nil), fitRows...)
	for _, d := range descs {
		if d.role != "heldout" {
			continue
		}
		work = append(work, d.rows...)
		_, _, st := solveMin(make([]float64, nK), work)
		if st != lpOptimal {
			notes = append(notes, fmt.Sprintf("留出实测 %s/%s（%s）落入拟合可行域之外",
				d.result.StripID, d.result.MeasurementID, d.result.StripLabel))
			break
		}
	}
	if len(notes) == 0 {
		notes = append(notes, "拟合与全部留出实测的联合约束无解")
	}
	return notes
}

// ---- 印样传播与渲染 ----

type pixelLocal struct {
	q    [3][]float64 // q[c][k]：邻域积分后通道 c 对 τ_k 的系数
	aAgg []float64    // 邻域内 Σ_i G[i][k]
}

func evaluateProof(p ProofSpec, req Request, rows []lpRow, tauStar []float64) (ProofResult, error) {
	if e := lens.ValidateInput(p.Input); e != nil {
		return ProofResult{}, e
	}
	imgs, e := lens.DecodeViews(p.Input)
	if e != nil {
		return ProofResult{}, e
	}
	b := imgs[0].Bounds()
	W, H := b.Dx(), b.Dy()
	nV := len(imgs)
	nK := len(req.Segments)
	tol := p.ColorTolerance
	if tol <= 0 {
		tol = req.ColorTolerance
	}
	if tol <= 0 {
		tol = 0.02
	}
	sheet := Sheet{DPI: p.Input.DPI, LPI: p.Input.LPI, Slant: p.Input.Slant, Phase: p.Input.Phase}
	ax := lens.PhaseAx(p.Input)
	radius := int(math.Ceil(0.5 / ax))
	if radius < 0 {
		radius = 0
	}

	pr := ProofResult{
		ID: p.ID, Label: p.Label, Width: W, Height: H, ColorTolerance: tol,
		Views: make([]ViewLightRange, nV),
	}
	for i, v := range p.Input.Views {
		pr.Views[i] = ViewLightRange{Name: v.Name, LinearMin: [3]float64{}, LinearMax: [3]float64{}}
	}

	proofImg := image.NewNRGBA(image.Rect(0, 0, W, H))
	netImg := image.NewNRGBA(image.Rect(0, 0, W, H))
	mapImg := image.NewNRGBA(image.Rect(0, 0, W, H))

	// P[i][c][k]：整张印样原稿视条 i 的线性光系数（逐像素、不归一）。
	P := make([][3][]float64, nV)
	for i := 0; i < nV; i++ {
		for c := 0; c < 3; c++ {
			P[i][c] = make([]float64, nK)
		}
	}
	gbar := make([]float64, nK)
	maxSpread := 0.0

	for y := 0; y < H; y++ {
		rowG := make([][][]float64, W)
		for x := 0; x < W; x++ {
			rowG[x] = JointViewSegment(nV, sheet, x, y, req.Segments)
		}
		for x := 0; x < W; x++ {
			Gc := rowG[x]
			// 整图聚合（中心像素）。
			for i := 0; i < nV; i++ {
				col := lens.LinearColor(imgs[i].At(x, y))
				for c := 0; c < 3; c++ {
					for k := 0; k < nK; k++ {
						P[i][c][k] += col[c] * Gc[i][k]
					}
				}
			}
			for k := 0; k < nK; k++ {
				for i := 0; i < nV; i++ {
					gbar[k] += Gc[i][k]
				}
			}

			// 观察邻域积分（与 lens.proofRow 的半径一致，沿 x）。
			loc := pixelLocal{q: [3][]float64{make([]float64, nK), make([]float64, nK), make([]float64, nK)}, aAgg: make([]float64, nK)}
			loX := max(0, x-radius)
			hiX := min(W, x+radius+1)
			for xp := loX; xp < hiX; xp++ {
				Gp := rowG[xp]
				for k := 0; k < nK; k++ {
					for i := 0; i < nV; i++ {
						loc.aAgg[k] += Gp[i][k]
					}
				}
				for i := 0; i < nV; i++ {
					col := lens.LinearColor(imgs[i].At(xp, y))
					for c := 0; c < 3; c++ {
						for k := 0; k < nK; k++ {
							loc.q[c][k] += col[c] * Gp[i][k]
						}
					}
				}
			}

			d := make([]float64, nK)
			for k := 0; k < nK; k++ {
				for c := 0; c < 3; c++ {
					d[k] += loc.q[c][k]
				}
			}
			_, dMin, dStatus := solveMin(d, rows)
			if dStatus != lpOptimal || dMin <= lightEps {
				pr.DarkPixels++
				proofImg.SetNRGBA(x, y, color.NRGBA{R: 12, G: 12, B: 16, A: 255})
				netImg.SetNRGBA(x, y, color.NRGBA{R: 0, G: 0, B: 0, A: 255})
				if (x+y)%2 == 0 {
					mapImg.SetNRGBA(x, y, color.NRGBA{R: 70, G: 70, B: 80, A: 255})
				} else {
					mapImg.SetNRGBA(x, y, color.NRGBA{R: 40, G: 40, B: 48, A: 255})
				}
				pr.UnconfirmablePixels++
				continue
			}

			pixelSpread := 0.0
			nLo := [3]float64{}
			nHi := [3]float64{}
			for c := 0; c < 3; c++ {
				l, h, ok := ratioRange(loc.q[c], d, rows)
				if !ok {
					l, h = 0, 1
				}
				nLo[c], nHi[c] = l, h
				if s := h - l; s > pixelSpread {
					pixelSpread = s
				}
			}
			if pixelSpread > maxSpread {
				maxSpread = pixelSpread
			}

			// 代表性可行响应下的归一颜色（确认图与校样着色用）。
			dStar := dot(d, tauStar)
			var norm [3]float64
			for c := 0; c < 3; c++ {
				if dStar > lightEps {
					norm[c] = clamp01(dot(loc.q[c], tauStar) / dStar)
				}
			}
			// 校样图：按观察邻域的透过面积做光平均（保留归一前亮度）。
			aStar := dot(loc.aAgg, tauStar)
			var obs [3]float64
			if aStar > lightEps {
				for c := 0; c < 3; c++ {
					obs[c] = clamp01(dot(loc.q[c], tauStar) / aStar)
				}
			}
			proofImg.SetNRGBA(x, y, color.NRGBA{
				R: lens.LinearToSRGB(obs[0]), G: lens.LinearToSRGB(obs[1]), B: lens.LinearToSRGB(obs[2]), A: 255,
			})
			netBright := (obs[0] + obs[1] + obs[2]) / 3
			gv := lens.LinearToSRGB(netBright)
			netImg.SetNRGBA(x, y, color.NRGBA{R: gv, G: gv, B: gv, A: 255})

			if pixelSpread <= tol {
				pr.ConfirmablePixels++
				mapImg.SetNRGBA(x, y, color.NRGBA{
					R: lens.LinearToSRGB(norm[0]), G: lens.LinearToSRGB(norm[1]), B: lens.LinearToSRGB(norm[2]), A: 255,
				})
			} else {
				pr.UnconfirmablePixels++
				if (x+y)%2 == 0 {
					mapImg.SetNRGBA(x, y, color.NRGBA{R: 214, G: 64, B: 120, A: 255})
				} else {
					mapImg.SetNRGBA(x, y, color.NRGBA{R: 122, G: 22, B: 66, A: 255})
				}
			}
		}
	}

	pr.ColorSpread = maxSpread

	// 各视图贡献的线性光范围（归一前净亮度，整图求和）。
	for i := 0; i < nV; i++ {
		var brightObj []float64 = make([]float64, nK)
		for c := 0; c < 3; c++ {
			lo, hi, ok := linearRange(P[i][c], rows)
			if ok {
				pr.Views[i].LinearMin[c] = cleanNonNeg(lo)
				pr.Views[i].LinearMax[c] = cleanNonNeg(hi)
			}
			for k := 0; k < nK; k++ {
				brightObj[k] += P[i][c][k]
			}
		}
		lo, hi, ok := linearRange(brightObj, rows)
		if ok {
			pr.Views[i].BrightnessMin = cleanNonNeg(lo)
			pr.Views[i].BrightnessMax = cleanNonNeg(hi)
		}
	}

	// 总透光（整图净线性光）与平均分段透过率。
	dp := make([]float64, nK)
	pc := [3][]float64{make([]float64, nK), make([]float64, nK), make([]float64, nK)}
	for i := 0; i < nV; i++ {
		for c := 0; c < 3; c++ {
			for k := 0; k < nK; k++ {
				dp[k] += P[i][c][k]
				pc[c][k] += P[i][c][k]
			}
		}
	}
	if lo, hi, ok := linearRange(dp, rows); ok {
		pr.TotalLightMin = cleanNonNeg(lo)
		pr.TotalLightMax = cleanNonNeg(hi)
	}
	meanG := make([]float64, nK)
	area := float64(W * H)
	for k := range gbar {
		meanG[k] = gbar[k] / area
	}
	if lo, hi, ok := linearRange(meanG, rows); ok {
		pr.TransmittanceMin = clean01(lo)
		pr.TransmittanceMax = clean01(hi)
	}
	for c := 0; c < 3; c++ {
		if lo, hi, ok := ratioRange(pc[c], dp, rows); ok {
			pr.ColorMin[c] = clean01(lo)
			pr.ColorMax[c] = clean01(hi)
		}
	}

	pr.Status = "deliverable"
	switch {
	case pr.TotalLightMin <= lightEps:
		pr.Status = "no_light"
	case maxSpread > tol:
		pr.Status = "ambiguous"
	}

	png, e := lens.EncodePNG(proofImg)
	if e != nil {
		return pr, e
	}
	pr.ProofPNG = png
	netPNG, e := lens.EncodePNG(netImg)
	if e != nil {
		return pr, e
	}
	pr.NetPNG = netPNG
	mapPNG, e := lens.EncodePNG(mapImg)
	if e != nil {
		return pr, e
	}
	pr.ConfirmMapPNG = mapPNG
	return pr, nil
}

func dot(a, b []float64) float64 {
	s := 0.0
	for i := range a {
		s += a[i] * b[i]
	}
	return s
}

func validateRequest(req Request) error {
	if len(req.Segments) < 1 || len(req.Segments) > 12 {
		return fmt.Errorf("工单需给出 1 至 12 个周期性相位分段")
	}
	seenSeg := map[string]bool{}
	for k, s := range req.Segments {
		if strings.TrimSpace(s.ID) == "" || len(s.ID) > 48 || seenSeg[s.ID] {
			return fmt.Errorf("分段 ID 须非空且唯一")
		}
		seenSeg[s.ID] = true
		if !finite(s.Start) || !finite(s.End) || s.End <= s.Start {
			return fmt.Errorf("分段 %s 的相位区间无效", s.ID)
		}
		if k > 0 && math.Abs(s.Start-req.Segments[k-1].End) > 1e-7 {
			return fmt.Errorf("相位分段须首尾相接覆盖一个周期（%s 与 %s 之间有缺口或重叠）", req.Segments[k-1].ID, s.ID)
		}
	}
	span := req.Segments[len(req.Segments)-1].End - req.Segments[0].Start
	if math.Abs(span-1) > 1e-6 {
		return fmt.Errorf("相位分段总跨度须为一个柱周期（当前 %.6f）", span)
	}
	if len(req.Strips) < 1 {
		return fmt.Errorf("至少需要一张试条")
	}
	seenStrip := map[string]bool{}
	excluded := map[string]bool{}
	for _, id := range req.Exclude {
		excluded[id] = true
	}
	for _, st := range req.Strips {
		if strings.TrimSpace(st.ID) == "" || seenStrip[st.ID] {
			return fmt.Errorf("试条 ID 须非空且唯一")
		}
		seenStrip[st.ID] = true
		if st.Role != "fitting" && st.Role != "heldout" {
			return fmt.Errorf("试条 %s 的角色须为 fitting 或 heldout", st.ID)
		}
		if e := validateSheet(st.Sheet); e != nil {
			return fmt.Errorf("试条 %s：%w", st.ID, e)
		}
		if len(st.Measurements) < 1 {
			return fmt.Errorf("试条 %s 至少包含一次实测", st.ID)
		}
		seenM := map[string]bool{}
		for _, m := range st.Measurements {
			if strings.TrimSpace(m.ID) == "" || seenM[m.ID] {
				return fmt.Errorf("试条 %s 的实测 ID 须非空且唯一", st.ID)
			}
			seenM[m.ID] = true
			if m.Window.X0 < 0 || m.Window.Y0 < 0 || m.Window.X1 <= m.Window.X0 || m.Window.Y1 <= m.Window.Y0 {
				return fmt.Errorf("实测 %s/%s 的测窗矩形无效", st.ID, m.ID)
			}
			if m.Window.X1 > 10000 || m.Window.Y1 > 10000 || m.Window.pixels() > 1<<20 {
				return fmt.Errorf("实测 %s/%s 的测窗超出尺寸限制", st.ID, m.ID)
			}
			if m.BandEnd <= m.BandStart || m.BandEnd-m.BandStart > 4 {
				return fmt.Errorf("实测 %s/%s 的亮带相位区间无效", st.ID, m.ID)
			}
			if m.Reflectance < 0 || m.Reflectance > 100 || !finite(m.Reflectance) {
				return fmt.Errorf("实测 %s/%s 的线性反射亮度超出范围", st.ID, m.ID)
			}
			if m.Value < 0 || !finite(m.Value) || m.Error < 0 || !finite(m.Error) {
				return fmt.Errorf("实测 %s/%s 的亮度或误差范围无效", st.ID, m.ID)
			}
		}
	}
	for id := range excluded {
		if !seenStrip[id] {
			return fmt.Errorf("排除的试条 %s 不存在", id)
		}
	}
	seenProof := map[string]bool{}
	for _, p := range req.Proofs {
		if strings.TrimSpace(p.ID) == "" || seenProof[p.ID] {
			return fmt.Errorf("印样 ID 须非空且唯一")
		}
		seenProof[p.ID] = true
		if p.ColorTolerance < 0 || p.ColorTolerance > 1 || !finite(p.ColorTolerance) {
			return fmt.Errorf("印样 %s 的颜色误差须在 0 至 1 之间", p.ID)
		}
		if e := lens.ValidateInput(p.Input); e != nil {
			return fmt.Errorf("印样 %s：%w", p.ID, e)
		}
	}
	return nil
}

func validateSheet(s Sheet) error {
	if s.DPI < 72 || s.DPI > 2400 || s.LPI < 5 || s.LPI > 240 || s.DPI/s.LPI < 2 || s.DPI/s.LPI > 80 {
		return fmt.Errorf("片材参数需 DPI 72–2400、LPI 5–240、每柱 2–80 像素")
	}
	if s.Slant < -45 || s.Slant > 45 || s.Phase < -1 || s.Phase > 1 {
		return fmt.Errorf("斜角须在 ±45°、相位须在 ±1 周期内")
	}
	return nil
}
