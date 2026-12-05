package lens

import (
	"fmt"
	"strings"
)

func validate(in Input) error {
	if len(in.Views) < 2 || len(in.Views) > 8 {
		return fmt.Errorf("需提供 2 至 8 张视图")
	}
	if in.DPI < 72 || in.DPI > 2400 || in.LPI < 5 || in.LPI > 240 || in.DPI/in.LPI < 2 || in.DPI/in.LPI > 80 {
		return fmt.Errorf("打印分辨率需为 72–2400 DPI，柱镜 5–240 LPI，每柱需占 2–80 像素")
	}
	if in.Slant < -45 || in.Slant > 45 || in.Phase < -1 || in.Phase > 1 || in.Offset < -.5 || in.Offset > .5 {
		return fmt.Errorf("斜角、对位相位或观察偏移超出范围")
	}
	if in.Observer < 0 || in.Observer >= len(in.Views) {
		return fmt.Errorf("观察视图不存在")
	}
	names := map[string]bool{}
	for _, view := range in.Views {
		name := strings.TrimSpace(view.Name)
		if name == "" || len(name) > 96 || names[name] {
			return fmt.Errorf("各视图名称须非空且唯一")
		}
		names[name] = true
	}
	return validateScratches(in.Scratches)
}
