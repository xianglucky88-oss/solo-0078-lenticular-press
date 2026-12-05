package product

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"local/lenticular-press/internal/lens"
	"math"
)

func sample() lens.Input {
	input := lens.Input{DPI: 600, LPI: 100, Slant: 7, Phase: .12, Observer: 0}
	// 演示用划痕：毫米坐标基于 280×176 像素、600 DPI 的成品片材（11.86×7.45 mm）。
	// 斜划痕与横划痕在中部相交，重叠处各自独立衰减；斜划痕下段超出已测范围，
	// 未测区只能按 range 给透光范围。
	input.Scratches = &lens.Scratches{
		Items: []lens.ScratchItem{
			{Polygon: [][]float64{{2, 0}, {3.1, 0}, {6, 7.4507}, {4.9, 7.4507}}, Transmission: .45},
			{Polygon: [][]float64{{0, 2.6}, {11.8534, 1.8}, {11.8534, 2.6}, {0, 3.4}}, Transmission: .7},
		},
		Measured: [][][]float64{{{-.5, -.5}, {12.4, -.5}, {12.4, 6}, {-.5, 6}}},
		Range:    &[2]float64{0, 1},
	}
	shades := []color.NRGBA{{R: 229, G: 126, B: 61, A: 255}, {R: 104, G: 216, B: 161, A: 255}, {R: 121, G: 166, B: 255, A: 255}}
	names := []string{"左视", "中视", "右视"}
	for i, ink := range shades {
		im := image.NewNRGBA(image.Rect(0, 0, 280, 176))
		for y := 0; y < 176; y++ {
			for x := 0; x < 280; x++ {
				tone := uint8(22 + (176-y)/6)
				c := color.NRGBA{R: tone, G: tone + 7, B: tone + 14, A: 255}
				if x%40 == 0 || y%32 == 0 {
					c = color.NRGBA{R: tone + 22, G: tone + 26, B: tone + 32, A: 255}
				}
				dx, dy := float64(x-(105+32*i)), float64(y-82)
				if math.Abs(dx)+math.Abs(dy)*1.2 < 57 && math.Abs(dx)+math.Abs(dy)*1.2 > 27 {
					c = ink
				}
				if x > 30 && x < 250 && y >= 131+i*5 && y < 135+i*5 {
					c = ink
				}
				im.SetNRGBA(x, y, c)
			}
		}
		var b bytes.Buffer
		if e := png.Encode(&b, im); e != nil {
			panic(e)
		}
		input.Views = append(input.Views, lens.View{Name: names[i], PNG: b.Bytes()})
	}
	return input
}
