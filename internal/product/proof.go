package product

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"local/lenticular-press/internal/lens"
	"local/lenticular-press/internal/webkit"
	"math"
)

func call(p webkit.Probe, in lens.Input) (lens.Report, error) {
	var r lens.Report
	e := p.Call("POST", endpoint, in, &r, 200)
	return r, e
}
func checks() map[string]webkit.Check {
	return map[string]webkit.Check{
		"phase": func(p webkit.Probe) error {
			in := sample()
			a, e := call(p, in)
			if e != nil {
				return e
			}
			in.Phase -= 1
			b, e := call(p, in)
			if e != nil {
				return e
			}
			if !bytes.Equal(a.Print, b.Print) || math.Abs(*a.Metrics.Crosstalk-*b.Metrics.Crosstalk) > 1e-10 {
				return fmt.Errorf("周期相位改变了印样")
			}
			return nil
		},
		"conservation": func(p webkit.Probe) error {
			var in lens.Input
			if e := p.Call("GET", endpoint+"/sample", nil, &in, 200); e != nil {
				return e
			}
			r, e := call(p, in)
			if e != nil {
				return e
			}
			a, b := 0.0, 0.0
			for _, v := range r.Metrics.Shares {
				a += v.Print
				if v.Observed == nil {
					return fmt.Errorf("演示应有可见光窗")
				}
				b += *v.Observed
			}
			if math.Abs(a-1) > 1e-8 || math.Abs(b-1) > 1e-8 {
				return fmt.Errorf("打印或观察面积不守恒")
			}
			return nil
		},
		"observer": func(p webkit.Probe) error {
			in := sample()
			in.Slant = 0
			in.Phase = 0
			a, e := call(p, in)
			if e != nil {
				return e
			}
			in.Offset = 1.0 / 3
			b, e := call(p, in)
			if e != nil {
				return e
			}
			if !bytes.Equal(a.Print, b.Print) || bytes.Equal(a.Proof, b.Proof) || *a.Metrics.Crosstalk > .00001 || *b.Metrics.Crosstalk < .99 {
				return fmt.Errorf("观察相位不应改印样，且应改变实际视角归属")
			}
			return nil
		},
		"export": func(p webkit.Probe) error {
			r, e := call(p, sample())
			if e != nil {
				return e
			}
			c, e := png.DecodeConfig(bytes.NewReader(r.Print))
			if e != nil {
				return e
			}
			if c.Width != 280 || c.Height != 176 || string(r.Print[37:41]) != "pHYs" || binary.BigEndian.Uint32(r.Print[41:45]) != 23622 {
				return fmt.Errorf("输出尺寸或物理分辨率错误")
			}
			return nil
		},
		"invalid": func(p webkit.Probe) error {
			in := sample()
			in.LPI = 400
			return p.Call("POST", endpoint, in, nil, 422)
		},
		// 划痕核对：600 DPI、100 LPI、3 视图、无斜角，每柱 6 像素、每个视窗 2 像素。
		// 划痕甲 [1,7]px 穿过两个窄视窗（[0,2) 与 [6,8)）的边缘；
		// 划痕乙 [6,8]px 只在第二个视窗里与甲重叠（[6,7)）。
		"scratch": func(p webkit.Probe) error {
			const s = 25.4 / 600 // 每像素毫米
			rect := func(x0, y0, x1, y1 float64) [][]float64 {
				return [][]float64{{x0 * s, y0 * s}, {x1 * s, y0 * s}, {x1 * s, y1 * s}, {x0 * s, y1 * s}}
			}
			in := lens.Input{DPI: 600, LPI: 100, Observer: 0}
			shades := []color.NRGBA{{R: 255, G: 255, B: 255, A: 255}, {R: 255, A: 255}, {B: 255, A: 255}}
			names := []string{"视一", "视二", "视三"}
			for i, c := range shades {
				im := image.NewNRGBA(image.Rect(0, 0, 24, 4))
				for y := 0; y < 4; y++ {
					for x := 0; x < 24; x++ {
						im.SetNRGBA(x, y, c)
					}
				}
				var b bytes.Buffer
				if e := png.Encode(&b, im); e != nil {
					return e
				}
				in.Views = append(in.Views, lens.View{Name: names[i], PNG: b.Bytes()})
			}
			items := []lens.ScratchItem{
				{Polygon: rect(1, 0, 7, 4), Transmission: .5},
				{Polygon: rect(6, 0, 8, 4), Transmission: .2},
			}
			clean, e := call(p, in)
			if e != nil {
				return e
			}
			with := in
			with.Scratches = &lens.Scratches{Items: items, Measured: [][][]float64{rect(-1, -1, 25, 5)}}
			got, e := call(p, with)
			if e != nil {
				return e
			}
			if got.Scratch == nil {
				return fmt.Errorf("装划痕柱镜后缺少划痕校样")
			}
			if clean.Scratch != nil {
				return fmt.Errorf("未装划痕时不应有划痕校样")
			}
			if !bytes.Equal(clean.Print, got.Print) {
				return fmt.Errorf("划痕不应改变打印印样")
			}
			if bytes.Equal(clean.Proof, got.Scratch.Proof) {
				return fmt.Errorf("划痕校样应与未装划痕的同印样不同")
			}
			if math.Abs(clean.Metrics.MeanAperture-1.0/3) > 1e-9 {
				return fmt.Errorf("未装划痕的平均光窗应为 1/3，实际 %v", clean.Metrics.MeanAperture)
			}
			// 各列剩余光：视窗列 0→1、1→0.5（甲）、6→0.5·0.2（甲∩乙）、7→0.2（乙），
			// 12/13/18/19→1；甲虽盖住 2–5 列视条，但观察窗看不到，不应受影响。
			want := map[int]float64{0: 1, 1: .5, 6: .1, 7: .2, 12: 1, 13: 1, 18: 1, 19: 1}
			img, e := png.Decode(bytes.NewReader(got.Scratch.Remaining))
			if e != nil {
				return e
			}
			for x := 0; x < 24; x++ {
				r, g, b, _ := img.At(x, 0).RGBA()
				if r != g || g != b {
					return fmt.Errorf("全部实测时剩余光窗应为灰阶，第 %d 列不是", x)
				}
				got8, want8 := int(r>>8), int(math.Round(255*want[x]))
				if got8 < want8-1 || got8 > want8+1 {
					return fmt.Errorf("第 %d 列剩余光应为 %d，实际 %d", x, want8, got8)
				}
			}
			m := got.Scratch.Metrics
			near := func(v, w float64) bool { return math.Abs(v-w) <= 1e-9 }
			if !m.Measured || m.Voids || m.Affected != 0 {
				return fmt.Errorf("全部实测时不应有未测影响：%+v", m)
			}
			if !near(m.Loss[0], .275) || !near(m.Loss[1], .275) {
				return fmt.Errorf("亮度损失应为 0.275，实际 %v", m.Loss)
			}
			if !near(m.MeanLight[0], 5.8/24) || !near(m.MeanLight[1], 5.8/24) {
				return fmt.Errorf("平均剩余光应为 %v，实际 %v", 5.8/24, m.MeanLight)
			}
			for i, sh := range m.Shares {
				want := 0.0
				if i == 0 {
					want = 1
				}
				if sh.Observed == nil || !near(sh.Observed[0], want) || !near(sh.Observed[1], want) {
					return fmt.Errorf("视图 %d 剩余光占比应为 %v，实际 %v", i, want, sh.Observed)
				}
			}
			if m.Crosstalk == nil || !near(m.Crosstalk[0], 0) || !near(m.Crosstalk[1], 0) {
				return fmt.Errorf("串入应为 0，实际 %v", m.Crosstalk)
			}
			// 实测不足：已测范围只盖 x<5px，甲的 [5,7] 与整条乙只能按 [0,1] 给范围。
			un := in
			un.Scratches = &lens.Scratches{Items: items, Measured: [][][]float64{rect(-1, -1, 5, 5)}}
			r, e := call(p, un)
			if e != nil {
				return e
			}
			um := r.Scratch.Metrics
			if um.Measured || um.Voids {
				return fmt.Errorf("应有未测影响：%+v", um)
			}
			if !near(um.Loss[0], .0625) || !near(um.Loss[1], .3125) {
				return fmt.Errorf("未测时亮度损失范围应为 [0.0625 0.3125]，实际 %v", um.Loss)
			}
			if !near(um.Affected, .25) {
				return fmt.Errorf("未测影响光量应为 0.25，实际 %v", um.Affected)
			}
			// 无效划痕资料应被拒绝。
			bad := with
			bad.Scratches = &lens.Scratches{Items: []lens.ScratchItem{{Polygon: [][]float64{{0, 0}, {s, s}}, Transmission: .5}}}
			if e := p.Call("POST", endpoint, bad, nil, 422); e != nil {
				return e
			}
			bad.Scratches = &lens.Scratches{Items: []lens.ScratchItem{{Polygon: rect(0, 0, 1, 1), Transmission: 1.5}}}
			if e := p.Call("POST", endpoint, bad, nil, 422); e != nil {
				return e
			}
			bad.Scratches = &lens.Scratches{Items: items, Range: &[2]float64{.8, .2}}
			return p.Call("POST", endpoint, bad, nil, 422)
		},
	}
}
