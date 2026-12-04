package product

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"

	"local/lenticular-press/internal/split"
	"local/lenticular-press/internal/webkit"
)

func splitWorkflowCheck(p webkit.Probe) error {
	var req split.Request
	if err := p.Call("GET", splitEndpoint+"/sample", nil, &req, 200); err != nil {
		return err
	}
	if req.Lens.LPI != split.DemoLPI || req.MaxSheetWidth != split.DemoMaxSheetW || req.Bleed != split.DemoBleed {
		return fmt.Errorf("split 样例参数不正确")
	}

	var nominal split.Report
	if err := p.Call("POST", splitEndpoint, req, &nominal, 200); err != nil {
		return err
	}
	plan := nominal.Plan
	if !equalIntSlice(plan.SelectedIndices, []int{0, 4}) || plan.SheetCount != 3 {
		return fmt.Errorf("HTTP split 未选出最少印张方案：%v / %d", plan.SelectedIndices, plan.SheetCount)
	}
	wantWidths := []int{103, 150, 135}
	for i, want := range wantWidths {
		if plan.Sheets[i].SourceWidth != want {
			return fmt.Errorf("sheet-%d 宽度 %d，预期 %d", i+1, plan.Sheets[i].SourceWidth, want)
		}
	}
	bad := plan.Candidates[1]
	if bad.SeamValid || bad.CrossedBoundary == nil || math.Abs(bad.CrossingBy-0.0309278351) > 1e-6 {
		return fmt.Errorf("越柱边候选核对失败：%+v", bad)
	}
	wide := plan.Candidates[3]
	if wide.FirstSheetWidth != 151 || wide.FirstSheetFits || !wide.SeamValid {
		return fmt.Errorf("出血超宽候选核对失败：%+v", wide)
	}

	original, err := decodeSplitPNG(req.Image)
	if err != nil {
		return err
	}
	assembly, err := decodeSplitPNG(nominal.Assembly.AssemblyPNG)
	if err != nil {
		return err
	}
	if !sameSplitPixels(original, assembly) {
		return fmt.Errorf("HTTP 分幅文件零偏移复装未复原整幅原稿")
	}

	gapReq := req
	gapReq.Placements = []split.Placement{{SheetID: "sheet-3", OffsetX: split.DemoGapOffset}}
	var gap split.Report
	if err := p.Call("POST", splitEndpoint, gapReq, &gap, 200); err != nil {
		return err
	}
	if len(gap.Assembly.Gaps) != 1 || gap.Assembly.Gaps[0].X != 232 || gap.Assembly.Gaps[0].Width != 2 {
		return fmt.Errorf("露底实贴记录诊断错误：%+v", gap.Assembly.Gaps)
	}
	gapImage, err := decodeSplitPNG(gap.Assembly.AssemblyPNG)
	if err != nil {
		return err
	}
	paper := color.NRGBA{R: plan.PaperRGB[0], G: plan.PaperRGB[1], B: plan.PaperRGB[2], A: 255}
	if splitPixelKey(gapImage.At(232, 48)) != splitPixelKey(paper) {
		return fmt.Errorf("空隙未使用工单纸底颜色")
	}

	overlapReq := req
	overlapReq.Placements = []split.Placement{{SheetID: "sheet-3", OffsetX: split.DemoOverlapOffset}}
	var overlap split.Report
	if err := p.Call("POST", splitEndpoint, overlapReq, &overlap, 200); err != nil {
		return err
	}
	if len(overlap.Assembly.Overlaps) != 1 {
		return fmt.Errorf("压盖实贴记录诊断错误：%+v", overlap.Assembly.Overlaps)
	}
	ov := overlap.Assembly.Overlaps[0]
	if ov.X != 230 || ov.Width != 2 || ov.TopSheetID != "sheet-3" || ov.LowerSheetID != "sheet-2" {
		return fmt.Errorf("压盖区间或前后顺序错误：%+v", ov)
	}
	overlapImage, err := decodeSplitPNG(overlap.Assembly.AssemblyPNG)
	if err != nil {
		return err
	}
	if splitPixelKey(overlapImage.At(230, 48)) != splitPixelKey(original.At(232, 48)) {
		return fmt.Errorf("重叠表层未按工单顺序保留 sheet-3 印刷像素")
	}
	if bytes.Equal(nominal.Assembly.ProofPNG, gap.Assembly.ProofPNG) ||
		bytes.Equal(nominal.Assembly.ProofPNG, overlap.Assembly.ProofPNG) {
		return fmt.Errorf("实贴偏移后观察校样不应与 nominal 相同")
	}

	// Invalid vertical geometry is rejected through the same production route.
	badGeometry := req
	badGeometry.Lens.Slant = 17
	return p.Call("POST", splitEndpoint, badGeometry, nil, 422)
}

func decodeSplitPNG(data []byte) (image.Image, error) {
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("split PNG 解码失败：%w", err)
	}
	return img, nil
}

func sameSplitPixels(a, b image.Image) bool {
	if a.Bounds() != b.Bounds() {
		return false
	}
	ba := a.Bounds()
	for y := ba.Min.Y; y < ba.Max.Y; y++ {
		for x := ba.Min.X; x < ba.Max.X; x++ {
			if splitPixelKey(a.At(x, y)) != splitPixelKey(b.At(x, y)) {
				return false
			}
		}
	}
	return true
}

func splitPixelKey(c color.Color) [4]uint32 {
	r, g, b, a := c.RGBA()
	return [4]uint32{r, g, b, a}
}

func equalIntSlice(a, b []int) bool {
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
