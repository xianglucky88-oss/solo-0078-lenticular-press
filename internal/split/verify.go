package split

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
)

// AssertDemoRun checks the deterministic non-integer-pitch verification story:
// a candidate barely crossing a column edge, bleed pushing a body-fitting
// candidate over the printer width, a base-revealing placement, and an
// overlapping placement whose work-order top layer wins.
func AssertDemoRun(run *DemoRun) error {
	if run == nil {
		return fmt.Errorf("缺少演示运行结果")
	}
	p := run.Nominal.Plan
	if !equalInts(p.SelectedIndices, []int{0, 4}) {
		return fmt.Errorf("最优裁缝序号应为 [0 4]，实际 %v", p.SelectedIndices)
	}
	if p.SheetCount != 3 || len(p.Sheets) != 3 {
		return fmt.Errorf("应选择 3 张印张，实际 %d 张", p.SheetCount)
	}
	wantWidths := []int{103, 150, 135}
	for i, want := range wantWidths {
		if p.Sheets[i].SourceWidth != want {
			return fmt.Errorf("sheet-%d 送印宽应为 %d，实际 %d（范围 [%d,%d)）", i+1, want, p.Sheets[i].SourceWidth, p.Sheets[i].SourceX, p.Sheets[i].SourceRight)
		}
	}
	if p.Sheets[1].SourceWidth > p.MaxSheetWidth {
		return fmt.Errorf("中间张含出血后超宽")
	}

	bad := p.Candidates[1]
	if bad.ID != "C1" || bad.SeamValid {
		return fmt.Errorf("C1 应因公差端点越柱边被判为不可选")
	}
	if bad.CrossedBoundary == nil {
		return fmt.Errorf("C1 缺少被越过的柱边坐标")
	}
	edge16 := 16 * DemoDPI / DemoLPI
	if math.Abs(*bad.CrossedBoundary-edge16) > 1e-8 {
		return fmt.Errorf("C1 越过柱边坐标应为 %.12f，实际 %.12f", edge16, *bad.CrossedBoundary)
	}
	if bad.CrossingBy <= 0.02 || bad.CrossingBy >= 0.05 {
		return fmt.Errorf("C1 应只刚越柱边约 0.0309 像素，实际 %.6f", bad.CrossingBy)
	}
	if bad.ToleranceHigh != 99 || bad.HighColumn != bad.LowColumn+1 {
		return fmt.Errorf("C1 端点分类异常：high=%d columns=%d/%d", bad.ToleranceHigh, bad.LowColumn, bad.HighColumn)
	}

	wide := p.Candidates[3]
	if wide.ID != "C3" || !wide.SeamValid {
		return fmt.Errorf("C3 柱镜位置本身应有效，仅宽度受限")
	}
	if wide.X != 144 || wide.FirstSheetWidth != 151 || wide.FirstSheetFits {
		return fmt.Errorf("C3 应表现为正文 144≤150，但加 7px 出血后 151 超宽")
	}

	original, err := decodePNGBytes(run.Base.Image)
	if err != nil {
		return err
	}
	nominalAssembly, err := decodePNGBytes(run.Nominal.Assembly.AssemblyPNG)
	if err != nil {
		return err
	}
	if !samePixels(original, nominalAssembly) {
		return fmt.Errorf("零偏移复装必须直接由分幅文件像素复原整幅原图，但像素不一致")
	}
	for i, sheet := range p.Sheets {
		img, err := decodePNGBytes(sheet.PNG)
		if err != nil {
			return fmt.Errorf("sheet-%d PNG 不可解码：%w", i+1, err)
		}
		if img.Bounds().Dx() != sheet.SourceWidth || img.Bounds().Dy() != DemoHeight {
			return fmt.Errorf("sheet-%d 像素尺寸与工单不符", i+1)
		}
	}

	gapAssembly, err := decodePNGBytes(run.Gap.Assembly.AssemblyPNG)
	if err != nil {
		return err
	}
	if len(run.Gap.Assembly.Gaps) != 1 || run.Gap.Assembly.Gaps[0].X != 232 || run.Gap.Assembly.Gaps[0].Width != 2 {
		return fmt.Errorf("露底记录应在 x=232 处有 2px 纸底空隙，实际 %+v", run.Gap.Assembly.Gaps)
	}
	paper := color.NRGBA{R: p.PaperRGB[0], G: p.PaperRGB[1], B: p.PaperRGB[2], A: 255}
	if rgbaKey(gapAssembly.At(232, 48)) != rgbaKey(paper) {
		return fmt.Errorf("空隙 x=232 应使用工单纸底颜色，实际 %v", gapAssembly.At(232, 48))
	}
	gapPhase, ok := findSheetPhase(run.Gap.Assembly.SheetPhases, "sheet-3")
	if !ok || gapPhase.PlacedX != 234 || math.Abs(gapPhase.PhaseShiftPeriods-2/(DemoDPI/DemoLPI)) > 1e-12 {
		return fmt.Errorf("露底记录的实贴相位未正确记录：%+v ok=%v", gapPhase, ok)
	}

	overlapAssembly, err := decodePNGBytes(run.Overlap.Assembly.AssemblyPNG)
	if err != nil {
		return err
	}
	if len(run.Overlap.Assembly.Overlaps) != 1 {
		return fmt.Errorf("压盖记录应有一处重叠，实际 %+v", run.Overlap.Assembly.Overlaps)
	}
	ov := run.Overlap.Assembly.Overlaps[0]
	if ov.X != 230 || ov.Width != 2 || ov.LowerSheetID != "sheet-2" || ov.TopSheetID != "sheet-3" {
		return fmt.Errorf("重叠区间/前后顺序异常：%+v", ov)
	}
	if rgbaKey(overlapAssembly.At(230, 48)) != rgbaKey(original.At(232, 48)) {
		return fmt.Errorf("重叠表层应按工单顺序留下 sheet-3 的源位置 x=232 像素")
	}
	if rgbaKey(overlapAssembly.At(231, 48)) != rgbaKey(original.At(233, 48)) {
		return fmt.Errorf("重叠 x=231 应留下 sheet-3 的源位置 x=233 像素")
	}
	overlapPhase, ok := findSheetPhase(run.Overlap.Assembly.SheetPhases, "sheet-3")
	if !ok || overlapPhase.PlacedX != 230 || math.Abs(overlapPhase.PhaseShiftPeriods+2/(DemoDPI/DemoLPI)) > 1e-12 {
		return fmt.Errorf("压盖记录的实贴相位未正确记录：%+v ok=%v", overlapPhase, ok)
	}
	if bytes.Equal(run.Nominal.Assembly.ProofPNG, run.Gap.Assembly.ProofPNG) ||
		bytes.Equal(run.Nominal.Assembly.ProofPNG, run.Overlap.Assembly.ProofPNG) {
		return fmt.Errorf("实贴偏移后的整块柱镜校样必须变化")
	}
	for name, data := range map[string][]byte{
		"nominal-proof": run.Nominal.Assembly.ProofPNG,
		"gap-proof":     run.Gap.Assembly.ProofPNG,
		"overlap-proof": run.Overlap.Assembly.ProofPNG,
	} {
		img, err := decodePNGBytes(data)
		if err != nil {
			return fmt.Errorf("%s 不是有效 PNG：%w", name, err)
		}
		if img.Bounds().Dx() != DemoWidth || img.Bounds().Dy() != DemoHeight {
			return fmt.Errorf("%s 校样尺寸错误", name)
		}
	}
	return nil
}

func decodePNGBytes(data []byte) (image.Image, error) {
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("PNG 解码失败：%w", err)
	}
	return img, nil
}

func rgbaKey(c color.Color) [4]uint32 {
	r, g, b, a := c.RGBA()
	return [4]uint32{r, g, b, a}
}

func samePixels(a, b image.Image) bool {
	if a == nil || b == nil || a.Bounds() != b.Bounds() {
		return false
	}
	ba := a.Bounds()
	for y := ba.Min.Y; y < ba.Max.Y; y++ {
		for x := ba.Min.X; x < ba.Max.X; x++ {
			if rgbaKey(a.At(x, y)) != rgbaKey(b.At(x, y)) {
				return false
			}
		}
	}
	return true
}

func equalInts(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func findSheetPhase(phases []SheetPlacementPhase, sheetID string) (SheetPlacementPhase, bool) {
	for _, phase := range phases {
		if phase.SheetID == sheetID {
			return phase, true
		}
	}
	return SheetPlacementPhase{}, false
}
