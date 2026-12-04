package diagnosis

import (
	"fmt"
	"math"
)

func validBound(b Bound, name string) error {
	if !finite(b.SearchMin) || !finite(b.SearchMax) || !finite(b.PassMin) || !finite(b.PassMax) {
		return fmt.Errorf("%s范围须为有限数", name)
	}
	if b.SearchMin <= 0 || b.SearchMax <= 0 || b.PassMin <= 0 || b.PassMax <= 0 {
		return fmt.Errorf("%s范围须为正数", name)
	}
	if b.SearchMin > b.SearchMax || b.PassMin > b.PassMax {
		return fmt.Errorf("%s范围下界不得大于上界", name)
	}
	if b.PassMin < b.SearchMin || b.PassMax > b.SearchMax {
		return fmt.Errorf("%s合格范围须落在搜索范围内", name)
	}
	return nil
}

func validate(in Input) error {
	if in.DPI < 72 || in.DPI > 2400 || in.LPI < 5 || in.LPI > 240 || in.DPI/in.LPI < 2 || in.DPI/in.LPI > 80 {
		return fmt.Errorf("打印分辨率需为 72–2400 DPI，柱镜 5–240 LPI，每柱需占 2–80 像素")
	}
	if e := validBound(in.Scale, "打印缩放"); e != nil {
		return e
	}
	if e := validBound(in.PitchMM, "实体柱距"); e != nil {
		return e
	}
	if len(in.Ruler) < 2 {
		return fmt.Errorf("定位尺至少需要两个标记")
	}
	if in.RulerTolerance <= 0 || !finite(in.RulerTolerance) {
		return fmt.Errorf("定位尺允许误差须为正数")
	}
	first := in.Ruler[0].PixelX
	if !finite(first) {
		return fmt.Errorf("定位尺像素坐标须为有限数")
	}
	if math.Abs(in.Ruler[0].Measured) > 1e-12 {
		return fmt.Errorf("定位尺首标记的实测间距应为 0")
	}
	labels := map[string]bool{}
	for i, point := range in.Ruler {
		if !finite(point.PixelX) || !finite(point.Measured) {
			return fmt.Errorf("定位尺第 %d 项含非有限数值", i+1)
		}
		if i > 0 && point.PixelX <= first {
			return fmt.Errorf("定位尺像素坐标须严格向右递增")
		}
		if point.Measured < 0 {
			return fmt.Errorf("定位尺实测间距不得为负")
		}
		if labels[point.Label] {
			return fmt.Errorf("定位尺标记名称须唯一：%q", point.Label)
		}
		labels[point.Label] = true
	}
	if len(in.Phases) < 2 {
		return fmt.Errorf("至少需要两个印张内相位测点")
	}
	phaseLabels := map[string]bool{}
	firstX := in.Phases[0].SheetMM
	if !finite(firstX) {
		return fmt.Errorf("相位测点横向位置须为有限数")
	}
	for i, point := range in.Phases {
		if !finite(point.SheetMM) || !finite(point.Measured) || !finite(point.Tol) {
			return fmt.Errorf("相位测点第 %d 项含非有限数值", i+1)
		}
		if point.Tol <= 0 || point.Tol >= 0.5 {
			return fmt.Errorf("相位允许误差须在 (0, 0.5) 圈之间")
		}
		if point.Measured < 0 || point.Measured >= 1 {
			return fmt.Errorf("相位实测值应以一柱为一圈并落在 [0,1)")
		}
		if i > 0 && point.SheetMM <= firstX {
			return fmt.Errorf("相位测点横向毫米位置须严格向右递增")
		}
		if phaseLabels[point.Label] {
			return fmt.Errorf("相位测点名称须唯一：%q", point.Label)
		}
		phaseLabels[point.Label] = true
	}
	return nil
}

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
