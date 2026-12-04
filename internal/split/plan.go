package split

import (
	"bytes"
	"fmt"
	"image/png"
	"sort"
	"strings"
)

const (
	maxImageWidth  = 4096
	maxImageHeight = 4096
	maxImagePixels = 60_000_000
	maxCandidates  = 1024
)

// ValidateRequest checks the work-order parameters before any image work.
func ValidateRequest(req Request) (int, int, error) {
	if len(req.Image) == 0 {
		return 0, 0, fmt.Errorf("缺少整幅原图 PNG")
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(req.Image))
	if err != nil {
		return 0, 0, fmt.Errorf("整幅原图不是有效 PNG：%w", err)
	}
	w, h := cfg.Width, cfg.Height
	if w < 1 || h < 1 || w > maxImageWidth || h > maxImageHeight || w*h > maxImagePixels {
		return 0, 0, fmt.Errorf("整幅原图尺寸 %d×%d 超出分幅处理限制", w, h)
	}
	if req.MaxSheetWidth < 1 || req.MaxSheetWidth > maxImageWidth {
		return 0, 0, fmt.Errorf("印机每张最大像素宽须为 1–%d", maxImageWidth)
	}
	if req.Bleed < 0 || req.Bleed > 512 {
		return 0, 0, fmt.Errorf("两侧出血宽须为 0–512 像素")
	}
	g := req.Lens
	if g.DPI < 72 || g.DPI > 2400 || g.LPI < 5 || g.LPI > 240 || g.DPI/g.LPI < 2 || g.DPI/g.LPI > 80 {
		return 0, 0, fmt.Errorf("DPI/LPI 必须给出每柱 2–80 像素的有效柱距")
	}
	if g.Slant != 0 {
		return 0, 0, fmt.Errorf("本工单针对平直竖柱片材，slant 必须为 0")
	}
	if g.Phase < -1 || g.Phase > 1 || g.Offset < -.5 || g.Offset > .5 {
		return 0, 0, fmt.Errorf("柱镜相位或观察偏移超出范围")
	}
	if g.Views < 2 || g.Views > 8 || g.Observer < 0 || g.Observer >= g.Views {
		return 0, 0, fmt.Errorf("视图数量须为 2–8，且观察视图编号有效")
	}
	if _, err := ParsePaperColor(req.BaseColor); err != nil {
		return 0, 0, err
	}
	if len(req.Candidates) > maxCandidates {
		return 0, 0, fmt.Errorf("候选裁缝最多 %d 条", maxCandidates)
	}
	seenID := map[string]bool{}
	seenX := map[int]bool{}
	for i, c := range req.Candidates {
		if c.X <= 0 || c.X >= w {
			return 0, 0, fmt.Errorf("候选 #%d 的裁缝位置 %d 不在整幅图内部", i, c.X)
		}
		if c.Tolerance < 0 || c.Tolerance > 1024 {
			return 0, 0, fmt.Errorf("候选 #%d 的装贴误差须为 0–1024 整数像素", i)
		}
		if c.Tolerance > c.X || c.Tolerance > w-c.X {
			return 0, 0, fmt.Errorf("候选 #%d 的公差端点超出整幅纸面", i)
		}
		if c.ID != "" {
			if seenID[c.ID] {
				return 0, 0, fmt.Errorf("候选裁缝编号重复：%s", c.ID)
			}
			seenID[c.ID] = true
		}
		if seenX[c.X] {
			return 0, 0, fmt.Errorf("候选裁缝位置重复：x=%d", c.X)
		}
		seenX[c.X] = true
	}
	seenSheet := map[string]bool{}
	for _, p := range req.Placements {
		if strings.TrimSpace(p.SheetID) == "" {
			return 0, 0, fmt.Errorf("实贴记录缺少印片编号")
		}
		if seenSheet[p.SheetID] {
			return 0, 0, fmt.Errorf("印片 %s 有多条实贴偏移记录", p.SheetID)
		}
		seenSheet[p.SheetID] = true
		if p.OffsetX < -w || p.OffsetX > w {
			return 0, 0, fmt.Errorf("印片 %s 的水平偏移超出可复核范围", p.SheetID)
		}
	}
	return w, h, nil
}

// NormalizedCandidates returns candidates ordered left-to-right. The returned
// slice indices are the candidate sequence numbers used by the tie rule.
func NormalizedCandidates(in []Candidate, w int) []Candidate {
	if len(in) > 0 {
		out := append([]Candidate(nil), in...)
		sort.SliceStable(out, func(i, j int) bool { return out[i].X < out[j].X })
		return out
	}
	out := make([]Candidate, 0, w-1)
	for x := 1; x < w; x++ {
		out = append(out, Candidate{ID: fmt.Sprintf("C%04d", x), X: x})
	}
	return out
}

// BuildPlan selects the minimum-cardinality feasible candidate sequence and
// constructs all file coordinate metadata.
func BuildPlan(w, h int, req Request) (*Plan, error) {
	candidates := NormalizedCandidates(req.Candidates, w)
	pitch := pitchPixels(req.Lens)
	paper, err := ParsePaperColor(req.BaseColor)
	if err != nil {
		return nil, err
	}
	plan := &Plan{
		FullWidth:     w,
		FullHeight:    h,
		MaxSheetWidth: req.MaxSheetWidth,
		Bleed:         req.Bleed,
		BaseColor:     strings.ToUpper(strings.TrimSpace(req.BaseColor)),
		PaperRGB:      paper,
		Pitch:         pitch,
		LensPhase:     req.Lens.Phase,
		TieBreak:      "印张数量最少；同数时按左至右候选序号字典序选择",
		Candidates:    make([]CandidateReport, len(candidates)),
	}
	if plan.BaseColor == "" {
		plan.BaseColor = "#F2E8D5"
	}

	seamValid := make([]bool, len(candidates))
	for i, c := range candidates {
		rep := seamCheck(c, w, req.Bleed, req.Lens)
		rep.Index = i
		// These are outer-role width checks. A candidate used as an internal
		// cut is instead checked together with its selected neighbors by
		// chooseSequence and BuildPlan's final rectangle validation.
		rep.FirstSheetFits = rep.FirstSheetWidth <= req.MaxSheetWidth
		rep.LastSheetFits = rep.LastSheetWidth <= req.MaxSheetWidth
		plan.Candidates[i] = rep
		seamValid[i] = rep.SeamValid
	}

	// The whole artwork fits one sheet: no internal seam and no seam bleed.
	if w <= req.MaxSheetWidth {
		plan.SelectedIndices = []int{}
		plan.Selected = []Cut{}
		plan.SheetCount = 1
		plan.StackOrder = []string{"sheet-1"}
		plan.Sheets = []Sheet{{
			ID: "sheet-1", Index: 0,
			SourceX: 0, SourceRight: w, SourceWidth: w,
			BodyX: 0, BodyWidth: w,
			LeftCutLocal: 0, RightCutLocal: w,
			NominalPlacementX: 0, Z: 0,
			GlobalPhase:     req.Lens.Phase,
			SourceLeftPhase: req.Lens.Phase,
			BodyLeftPhase:   req.Lens.Phase,
		}}
		if len(req.StackOrder) > 0 {
			if err := applyStackOrder(plan, req.StackOrder); err != nil {
				return nil, err
			}
		}
		return plan, nil
	}

	selected, err := chooseSequence(w, candidates, seamValid, req)
	if err != nil {
		return nil, err
	}
	plan.SelectedIndices = selected
	plan.Selected = make([]Cut, 0, len(selected))
	cutX := make([]int, 0, len(selected))
	for _, idx := range selected {
		c := candidates[idx]
		rep := plan.Candidates[idx]
		cut := Cut{
			CandidateIndex: idx,
			ID:             c.ID,
			X:              c.X,
			Tolerance:      c.Tolerance,
			RangeLow:       rep.ToleranceLow,
			RangeHigh:      rep.ToleranceHigh,
			Column:         *rep.Column,
		}
		plan.Selected = append(plan.Selected, cut)
		cutX = append(cutX, c.X)
	}
	plan.SheetCount = len(cutX) + 1
	plan.StackOrder = make([]string, plan.SheetCount)
	for i := range plan.StackOrder {
		plan.StackOrder[i] = fmt.Sprintf("sheet-%d", i+1)
	}

	bodyStart := make([]int, plan.SheetCount)
	bodyEnd := make([]int, plan.SheetCount)
	for i := 0; i < plan.SheetCount; i++ {
		if i > 0 {
			bodyStart[i] = cutX[i-1]
		}
		bodyEnd[i] = w
		if i < len(cutX) {
			bodyEnd[i] = cutX[i]
		}
	}
	for i := 0; i < plan.SheetCount; i++ {
		hasLeft := i > 0
		hasRight := i < len(cutX)
		sourceX := bodyStart[i]
		if hasLeft {
			sourceX -= req.Bleed
		}
		sourceRight := bodyEnd[i]
		if hasRight {
			sourceRight += req.Bleed
		}
		if sourceX < 0 || sourceRight > w || sourceRight <= sourceX {
			return nil, fmt.Errorf("sheet-%d 的出血裁切范围 [%d,%d) 超出整幅原图 [0,%d)", i+1, sourceX, sourceRight, w)
		}
		fileWidth := sourceRight - sourceX
		if fileWidth > req.MaxSheetWidth {
			return nil, fmt.Errorf("sheet-%d 送印宽度 %d（含接缝出血）超过最大像素宽 %d", i+1, fileWidth, req.MaxSheetWidth)
		}
		leftCut := 0
		rightCut := fileWidth
		if hasLeft {
			leftCut = bodyStart[i] - sourceX
		}
		if hasRight {
			rightCut = bodyEnd[i] - sourceX
		}
		sheet := Sheet{
			ID:                fmt.Sprintf("sheet-%d", i+1),
			Index:             i,
			SourceX:           sourceX,
			SourceRight:       sourceRight,
			SourceWidth:       fileWidth,
			BodyX:             bodyStart[i],
			BodyWidth:         bodyEnd[i] - bodyStart[i],
			LeftCutLocal:      leftCut,
			RightCutLocal:     rightCut,
			HasLeftSeam:       hasLeft,
			HasRightSeam:      hasRight,
			NominalPlacementX: bodyStart[i],
			Z:                 i,
			GlobalPhase:       req.Lens.Phase,
			SourceLeftPhase:   req.Lens.Phase + float64(sourceX)/pitch,
			BodyLeftPhase:     req.Lens.Phase + float64(bodyStart[i])/pitch,
		}
		plan.Sheets = append(plan.Sheets, sheet)
	}
	if len(req.StackOrder) > 0 {
		if err := applyStackOrder(plan, req.StackOrder); err != nil {
			return nil, err
		}
	}
	return plan, nil
}

func applyStackOrder(plan *Plan, order []string) error {
	if len(order) != len(plan.Sheets) {
		return fmt.Errorf("前后顺序须包含全部 %d 张印片", len(plan.Sheets))
	}
	z := map[string]int{}
	for i, id := range order {
		if _, ok := z[id]; ok {
			return fmt.Errorf("前后顺序中印片 %s 重复", id)
		}
		z[id] = i
	}
	for i := range plan.Sheets {
		s := &plan.Sheets[i]
		zi, ok := z[s.ID]
		if !ok {
			return fmt.Errorf("前后顺序缺少印片 %s", s.ID)
		}
		s.Z = zi
	}
	plan.StackOrder = append([]string(nil), order...)
	return nil
}

// chooseSequence finds the minimum number of cuts and, among equal-cardinality
// sequences, the lexicographically smallest candidate-index tuple.
func chooseSequence(w int, candidates []Candidate, seamValid []bool, req Request) ([]int, error) {
	n := len(candidates)
	m := req.MaxSheetWidth
	b := req.Bleed
	startOK := func(i int) bool {
		return seamValid[i] && candidates[i].X+b <= m
	}
	endOK := func(i int) bool {
		return seamValid[i] && w-candidates[i].X+b <= m
	}
	edgeOK := func(i, j int) bool {
		return seamValid[i] && seamValid[j] && candidates[j].X-candidates[i].X+2*b <= m
	}

	// tail[i] is the minimum number of selected candidates in a feasible path
	// whose first selected candidate is i and which closes at the right edge.
	tail := make([]int, n)
	for i := n - 1; i >= 0; i-- {
		if !seamValid[i] {
			continue
		}
		if endOK(i) {
			tail[i] = 1
			continue
		}
		best := 0
		for j := i + 1; j < n; j++ {
			if edgeOK(i, j) && tail[j] > 0 {
				if best == 0 || tail[j]+1 < best {
					best = tail[j] + 1
				}
			}
		}
		tail[i] = best
	}

	bestCount := 0
	first := -1
	for i := 0; i < n; i++ {
		if startOK(i) && tail[i] > 0 {
			if bestCount == 0 || tail[i] < bestCount {
				bestCount = tail[i]
				first = i
			}
		}
	}
	if first < 0 {
		return nil, fmt.Errorf("没有同时满足柱镜公差、出血宽度和印张宽度的候选裁缝组合")
	}
	// Among minimum-cardinality starts, candidate indices are scanned
	// left-to-right; retain the smallest first index with the global optimum.
	for i := 0; i < n; i++ {
		if startOK(i) && tail[i] == bestCount {
			first = i
			break
		}
	}

	sequence := make([]int, 0, bestCount)
	i := first
	remaining := bestCount
	for remaining > 0 {
		sequence = append(sequence, i)
		remaining--
		if remaining == 0 {
			break
		}
		next := -1
		for j := i + 1; j < n; j++ {
			if edgeOK(i, j) && tail[j] == remaining {
				next = j
				break
			}
		}
		if next < 0 {
			return nil, fmt.Errorf("候选序号 %d 的最优路径重建失败", i)
		}
		i = next
	}
	return sequence, nil
}

// WorkOrderDTO strips embedded PNG payloads and records output file names.
func (p *Plan) WorkOrderDTO(files []string) WorkOrder {
	wo := WorkOrder{Plan: *p, Sheets: make([]WorkOrderSheet, len(p.Sheets))}
	// Plan.Sheets still carry PNG bytes in the embedded copy; replace the
	// work-order-level sheet list with metadata-only copies.
	wo.Plan.Sheets = nil
	for i, s := range p.Sheets {
		sheet := s
		sheet.PNG = nil
		file := fmt.Sprintf("sheet-%d.png", i+1)
		if i < len(files) && files[i] != "" {
			file = files[i]
		}
		wo.Sheets[i] = WorkOrderSheet{Sheet: sheet, File: file}
	}
	return wo
}
