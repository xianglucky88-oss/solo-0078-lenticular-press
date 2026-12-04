package split

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// WriteDemo runs the deterministic verification scenario and writes the handoff
// files plus proof images into outDir.
func WriteDemo(ctx context.Context, outDir string) error {
	run, err := RunDemo(ctx)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return err
	}
	write := func(name string, data []byte) error {
		path := filepath.Join(outDir, name)
		if err := os.WriteFile(path, data, 0o644); err != nil {
			return fmt.Errorf("写入 %s：%w", name, err)
		}
		return nil
	}
	writeJSON := func(name string, value any) error {
		data, err := json.MarshalIndent(value, "", "  ")
		if err != nil {
			return err
		}
		return write(name, append(data, '\n'))
	}

	for i, view := range run.Views {
		if err := write(fmt.Sprintf("source-view-%d.png", i+1), view.PNG); err != nil {
			return err
		}
	}
	if err := write("full-woven-print.png", run.Base.Image); err != nil {
		return err
	}

	plan := run.Nominal.Plan
	sheetFiles := make([]string, len(plan.Sheets))
	for i, sheet := range plan.Sheets {
		name := fmt.Sprintf("sheet-%d.png", i+1)
		sheetFiles[i] = name
		if err := write(name, sheet.PNG); err != nil {
			return err
		}
	}
	workOrder := plan.WorkOrderDTO(sheetFiles)
	if err := writeJSON("work-order.json", workOrder); err != nil {
		return err
	}
	if err := writeJSON("split-report-nominal.json", run.Nominal); err != nil {
		return err
	}

	if err := write("assembly-nominal.png", run.Nominal.Assembly.AssemblyPNG); err != nil {
		return err
	}
	if err := write("proof-nominal.png", run.Nominal.Assembly.ProofPNG); err != nil {
		return err
	}
	if err := write("assembly-gap-base.png", run.Gap.Assembly.AssemblyPNG); err != nil {
		return err
	}
	if err := write("proof-gap-base.png", run.Gap.Assembly.ProofPNG); err != nil {
		return err
	}
	if err := writeJSON("placement-gap.json", run.Gap.Assembly); err != nil {
		return err
	}
	if err := write("assembly-overlap-top.png", run.Overlap.Assembly.AssemblyPNG); err != nil {
		return err
	}
	if err := write("proof-overlap-top.png", run.Overlap.Assembly.ProofPNG); err != nil {
		return err
	}
	if err := writeJSON("placement-overlap.json", run.Overlap.Assembly); err != nil {
		return err
	}
	if err := verifyWrittenSplitFiles(outDir, run); err != nil {
		return err
	}

	summary := map[string]any{
		"title":             "非整数柱距分幅、公差柱镜与实贴校样核对",
		"disk_file_recheck": "passed：重新读取磁盘 sheet-1.png…sheet-3.png 解码复装，装配图和校样像素与 API 结果一致",
		"parameters": map[string]any{
			"width": DemoWidth, "height": DemoHeight, "dpi": DemoDPI,
			"lpi": DemoLPI, "pitch_pixels": DemoDPI / DemoLPI,
			"phase": DemoPhase, "views": len(run.Views), "observer": 0,
			"max_sheet_width": DemoMaxSheetW, "bleed": DemoBleed,
			"paper_color": DemoPaperColor,
		},
		"selected_candidate_indices": plan.SelectedIndices,
		"selected_cuts":              plan.Selected,
		"sheet_widths":               []int{plan.Sheets[0].SourceWidth, plan.Sheets[1].SourceWidth, plan.Sheets[2].SourceWidth},
		"candidate_reports":          plan.Candidates,
		"required_edge_cases": map[string]any{
			"candidate_just_crosses_column_edge": map[string]any{
				"candidate_index": 1, "id": "C1", "x": 98, "tolerance": 1,
				"endpoint": 99, "boundary_x": plan.Candidates[1].CrossedBoundary,
				"crossing_by_pixels": plan.Candidates[1].CrossingBy,
			},
			"bleed_makes_body_fitting_candidate_overwidth": map[string]any{
				"candidate_index": 3, "id": "C3", "body_width": 144,
				"bleed": DemoBleed, "print_file_width": 151, "max_width": DemoMaxSheetW,
			},
			"actual_gap_reveals_paper": map[string]any{
				"record": "gap-base", "sheet_id": "sheet-3", "offset_x": DemoGapOffset,
				"gaps": run.Gap.Assembly.Gaps,
			},
			"actual_overlap_leaves_top_layer": map[string]any{
				"record": "overlap-top", "sheet_id": "sheet-3", "offset_x": DemoOverlapOffset,
				"overlaps":    run.Overlap.Assembly.Overlaps,
				"stack_order": plan.StackOrder,
			},
		},
		"artifacts": []string{
			"source-view-1.png", "source-view-2.png", "source-view-3.png",
			"full-woven-print.png", "sheet-1.png", "sheet-2.png", "sheet-3.png",
			"work-order.json", "assembly-nominal.png", "proof-nominal.png",
			"assembly-gap-base.png", "proof-gap-base.png", "placement-gap.json",
			"assembly-overlap-top.png", "proof-overlap-top.png", "placement-overlap.json",
		},
	}
	if err := writeJSON("verification-summary.json", summary); err != nil {
		return err
	}
	return nil
}

// verifyWrittenSplitFiles re-reads the PNG files actually written to disk and
// reassembles from those bytes. This checks the handoff path used by the team,
// not only the in-memory report payload.
func verifyWrittenSplitFiles(dir string, run *DemoRun) error {
	plan := run.Nominal.Plan
	diskPlan := plan
	diskPlan.Sheets = append([]Sheet(nil), plan.Sheets...)
	for i := range diskPlan.Sheets {
		name := fmt.Sprintf("sheet-%d.png", i+1)
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return err
		}
		if !bytes.Equal(data, plan.Sheets[i].PNG) {
			return fmt.Errorf("磁盘 %s 与报告中的分幅印刷像素字节不一致", name)
		}
		diskPlan.Sheets[i].PNG = data
	}
	rechecked, err := Assemble(&diskPlan, nil, run.Base.Lens)
	if err != nil {
		return err
	}
	diskAssembly, err := decodePNGBytes(rechecked.AssemblyPNG)
	if err != nil {
		return err
	}
	reportAssembly, err := decodePNGBytes(run.Nominal.Assembly.AssemblyPNG)
	if err != nil {
		return err
	}
	if !samePixels(diskAssembly, reportAssembly) {
		return fmt.Errorf("从磁盘分幅文件复装的实物层与报告不一致")
	}
	diskProof, err := decodePNGBytes(rechecked.ProofPNG)
	if err != nil {
		return err
	}
	reportProof, err := decodePNGBytes(run.Nominal.Assembly.ProofPNG)
	if err != nil {
		return err
	}
	if !samePixels(diskProof, reportProof) {
		return fmt.Errorf("从磁盘分幅文件生成的柱镜校样与报告不一致")
	}
	return nil
}
