package product

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image/png"
	"local/lenticular-press/internal/lens"
	"local/lenticular-press/internal/middle"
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
		"middle": func(p webkit.Probe) error {
			order, err := middle.DefaultOrder()
			if err != nil {
				return err
			}
			report, err := middle.Verify(order)
			if err != nil {
				return err
			}
			if !report.Pass {
				for _, check := range report.Checks {
					if !check.OK {
						return fmt.Errorf("middle：%s：%s", check.Name, check.Detail)
					}
				}
				return fmt.Errorf("middle 验收未通过")
			}
			return nil
		},
	}
}
