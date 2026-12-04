package product

import (
	"fmt"
	"local/lenticular-press/internal/lens"
	"local/lenticular-press/internal/webkit"
	"math"
	"net/http"
)

func bandsRoute() webkit.Routes {
	return webkit.Routes{Path: endpoint + "/bands", BodyLimit: 1 << 20, Sample: func() any { return bandSample() }, Work: bandWork, Checks: bandChecks()}
}
func bandWork(w http.ResponseWriter, r *http.Request) {
	var in lens.BandOrder
	if e := webkit.Decode(r, &in); e != nil {
		webkit.Problem(w, 400, e)
		return
	}
	out, e := lens.Plan(in)
	if e != nil {
		webkit.Problem(w, 422, e)
		return
	}
	webkit.JSON(w, 200, out)
}

// 展览样片：观察角很密，两个相邻观察角各占一条窄视带。
// 一柱四视图：左宽、窄一、窄二、右宽。斜角取 cos=0.6 的倍角关系，
// 使沿测量行一个相位周期恰好 15 像素、相位步进 1/15。
func bandViews() []lens.BandView {
	return []lens.BandView{
		{Name: "左宽", Low: 0, High: 0.37, Full: 1, Contrib: 0.5},
		{Name: "窄一", Low: 0.30, High: 0.55, Full: 1, Contrib: 0.5},
		{Name: "窄二", Low: 0.45, High: 0.71, Full: 1, Contrib: 0.5},
		{Name: "右宽", Low: 0.63, High: 1, Full: 1, Contrib: 0.5},
	}
}
func bandSlant() float64 { return math.Acos(0.8) * 180 / math.Pi }

// 可行工单：边界 0.34 与 0.51 允许按候选移动，测量行 3 与 7。
// 首选位置窄一没有全像素；(−δ,0) 与 (0,+δ) 移动总量同为最小。
func bandSample() lens.BandOrder {
	return lens.BandOrder{
		DPI: 1200, LPI: 100, Slant: bandSlant(), Phase: 0,
		Views: bandViews(),
		Bounds: []lens.Bound{
			{Prefer: 0.34, Candidates: []float64{0.32, 0.34, 0.36}},
			{Prefer: 0.51, Candidates: []float64{0.49, 0.51, 0.53}},
			{Prefer: 0.66, Candidates: []float64{0.66}},
		},
		Rows: []int{3, 7},
	}
}

// 窄带样张：窄带按毫米量够宽，却因相位斜切在首选位置没有一个全像素。
// 测量行 3 要求共享边界往 +δ 移，测量行 4 又恰好要求它往 −δ 移。
func narrowOrder() lens.BandOrder {
	return lens.BandOrder{
		DPI: 1200, LPI: 100, Slant: bandSlant(), Phase: 0,
		Views: bandViews(),
		Bounds: []lens.Bound{
			{Prefer: 0.34, Candidates: []float64{0.34}},
			{Prefer: 0.51, Candidates: []float64{0.48, 0.51, 0.53}},
			{Prefer: 0.66, Candidates: []float64{0.66}},
		},
		Rows: []int{3, 4},
	}
}

func bandChecks() map[string]webkit.Check {
	return map[string]webkit.Check{
		"bands": func(p webkit.Probe) error {
			var order lens.BandOrder
			if e := p.Call("GET", endpoint+"/bands/sample", nil, &order, 200); e != nil {
				return e
			}
			var ok lens.BandResult
			if e := p.Call("POST", endpoint+"/bands", order, &ok, 200); e != nil {
				return e
			}
			// 首选位置不可印；(−δ,0) 与 (0,+δ) 移动总量同为最小，
			// 持平依输入边界次序，应选先到的 (−δ,0)。
			if !ok.OK || math.Abs(ok.Moved-0.02) > 1e-9 || len(ok.Bounds) != 3 ||
				math.Abs(ok.Bounds[0]-0.32) > 1e-9 || math.Abs(ok.Bounds[1]-0.51) > 1e-9 || math.Abs(ok.Bounds[2]-0.66) > 1e-9 {
				return fmt.Errorf("可行工单应取最小移动并依输入次序持平：%+v", ok)
			}
			for _, row := range ok.Rows {
				for _, view := range row.Views {
					if !view.Pass {
						return fmt.Errorf("行 %d 视图 %s 应达标：%+v", row.Row, view.Name, view)
					}
				}
			}

			// 窄带样张：毫米量够宽，相位斜切却使首选位置没有全像素。
			hard := narrowOrder()
			narrowMM := 0.17 * 25.4 / hard.LPI
			pixelMM := 25.4 / hard.DPI
			if narrowMM <= pixelMM {
				return fmt.Errorf("窄带 %.4fmm 应宽过一个像素 %.4fmm", narrowMM, pixelMM)
			}
			var no lens.BandResult
			if e := p.Call("POST", endpoint+"/bands", hard, &no, 200); e != nil {
				return e
			}
			if no.OK {
				return fmt.Errorf("窄带工单两行要求相反，不应排出：%+v", no)
			}
			// 保留旧样：边界维持首选。
			if len(no.Bounds) != 3 || math.Abs(no.Bounds[0]-0.34) > 1e-9 || math.Abs(no.Bounds[1]-0.51) > 1e-9 || math.Abs(no.Bounds[2]-0.66) > 1e-9 {
				return fmt.Errorf("不可排时应保留旧样边界：%+v", no.Bounds)
			}
			// 指出导致无法排版的视带和行。
			want := []lens.Conflict{{View: "窄一", Rows: []int{3}}, {View: "窄二", Rows: []int{4}}}
			if len(no.Conflicts) != len(want) {
				return fmt.Errorf("冲突应为 %v，实际 %+v", want, no.Conflicts)
			}
			for i, c := range want {
				got := no.Conflicts[i]
				if got.View != c.View || len(got.Rows) != len(c.Rows) || got.Rows[0] != c.Rows[0] {
					return fmt.Errorf("冲突应为 %v，实际 %+v", want, no.Conflicts)
				}
			}
			// 首选位置下窄一在行 3、窄二在行 4 没有全像素。
			zero := func(row int, name string) bool {
				for _, rc := range no.Rows {
					if rc.Row != row {
						continue
					}
					for _, v := range rc.Views {
						if v.Name == name {
							return v.Full == 0 && !v.Pass
						}
					}
				}
				return false
			}
			if !zero(3, "窄一") || !zero(4, "窄二") {
				return fmt.Errorf("首选位置窄带应没有全像素：%+v", no.Rows)
			}
			// 单行各自可排，且两行要求的移动方向相反。
			one := func(row int, wantE2 float64) error {
				single := narrowOrder()
				single.Rows = []int{row}
				var got lens.BandResult
				if e := p.Call("POST", endpoint+"/bands", single, &got, 200); e != nil {
					return e
				}
				if !got.OK || len(got.Bounds) != 3 || math.Abs(got.Bounds[1]-wantE2) > 1e-9 {
					return fmt.Errorf("行 %d 单独应可排且边界移到 %.2f：%+v", row, wantE2, got)
				}
				return nil
			}
			if e := one(3, 0.53); e != nil {
				return e
			}
			if e := one(4, 0.48); e != nil {
				return e
			}
			return nil
		},
	}
}
