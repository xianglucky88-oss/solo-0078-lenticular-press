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
