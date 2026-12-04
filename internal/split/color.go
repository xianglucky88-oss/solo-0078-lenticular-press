package split

import (
	"fmt"
	"image/color"
	"strconv"
	"strings"
)

// ParsePaperColor accepts #rgb, #rrggbb and rrggbb paper/base colors.
func ParsePaperColor(value string) ([3]uint8, error) {
	s := strings.TrimSpace(value)
	if s == "" {
		return [3]uint8{242, 232, 213}, nil // warm work-order paper
	}
	s = strings.TrimPrefix(s, "#")
	if len(s) == 3 {
		r, err1 := strconv.ParseUint(string(s[0])+"0", 16, 8)
		g, err2 := strconv.ParseUint(string(s[1])+"0", 16, 8)
		bl, err3 := strconv.ParseUint(string(s[2])+"0", 16, 8)
		if err1 != nil || err2 != nil || err3 != nil {
			return [3]uint8{}, fmt.Errorf("纸底颜色无效：%q", value)
		}
		return [3]uint8{uint8(r), uint8(g), uint8(bl)}, nil
	}
	if len(s) != 6 {
		return [3]uint8{}, fmt.Errorf("纸底颜色须为 #rrggbb：%q", value)
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return [3]uint8{}, fmt.Errorf("纸底颜色无效：%q", value)
	}
	return [3]uint8{uint8(v >> 16), uint8(v >> 8), uint8(v)}, nil
}

func paperColor(c [3]uint8) color.NRGBA {
	return color.NRGBA{R: c[0], G: c[1], B: c[2], A: 255}
}
