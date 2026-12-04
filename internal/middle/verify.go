package middle

import (
	"fmt"
	"image"
	"math"
)

type Check struct {
	Name   string  `json:"name"`
	OK     bool    `json:"ok"`
	Detail string  `json:"detail"`
	Actual float64 `json:"actual,omitempty"`
	Want   float64 `json:"want,omitempty"`
}

type ProbeReport struct {
	Name     string   `json:"name"`
	X        int      `json:"x"`
	Y        int      `json:"y"`
	Coverage Coverage `json:"coverage"`
	Pixel    [3]uint8 `json:"pixel_rgb"`
	Expected [3]uint8 `json:"expected_rgb,omitempty"`
	Checks   []Check  `json:"checks"`
}

type VerificationReport struct {
	Pass                       bool          `json:"pass"`
	PairCount                  int           `json:"pair_count"`
	SubsamplesPerAxis          int           `json:"subsamples_per_axis"`
	MaxCoverageConservationErr float64       `json:"max_coverage_conservation_error"`
	Probes                     []ProbeReport `json:"probes"`
	Checks                     []Check       `json:"checks"`
}

func pixelAt(img *image.NRGBA, x, y int) [3]uint8 {
	p := img.PixOffset(x, y)
	return [3]uint8{img.Pix[p], img.Pix[p+1], img.Pix[p+2]}
}

func nearByte(a, b uint8, tol int) bool {
	d := int(a) - int(b)
	if d < 0 {
		d = -d
	}
	return d <= tol
}

func coverageAt(res *Result, x, y int) Coverage {
	return res.Coverage[y*res.Middle.Bounds().Dx()+x]
}

// Verify runs the mandated pillar/background/gap acceptance checks.
func Verify(o *Order) (*VerificationReport, error) {
	res, err := Synthesize(o)
	if err != nil {
		return nil, err
	}
	left, err := decodeNRGBA(o.LeftPNG)
	if err != nil {
		return nil, err
	}
	right, err := decodeNRGBA(o.RightPNG)
	if err != nil {
		return nil, err
	}

	rep := &VerificationReport{PairCount: len(o.Pairs), SubsamplesPerAxis: Subsamples}
	maxErr := 0.0
	for _, c := range res.Coverage {
		sum := c.Both + c.LeftOnly + c.RightOnly + c.Pending
		maxErr = math.Max(maxErr, math.Abs(sum-1))
	}
	rep.MaxCoverageConservationErr = maxErr
	rep.Checks = append(rep.Checks, Check{
		Name: "coverage-conservation", OK: maxErr < 1e-12,
		Detail: fmt.Sprintf("max |both+left+right+pending-1| = %.3g", maxErr),
		Actual: maxErr, Want: 0,
	})
	rep.Checks = append(rep.Checks, Check{
		Name: "confirmed-pairs-exist", OK: len(o.Pairs) > 1000,
		Detail: fmt.Sprintf("%d explicit same-surface pixel pairs", len(o.Pairs)),
		Actual: float64(len(o.Pairs)), Want: 1000,
	})

	// Probe 1: fractional pillar edge in one output pixel. Its left half is
	// the pillar confirmed by both endpoint views; its right half is the
	// background newly exposed to the middle camera and only proven by L.
	c := coverageAt(res, 96, 80)
	pp := res.Middle.NRGBAAt(96, 80)
	pillarL := pixelAt(left, 91, 80)
	pillarR := pixelAt(right, 100, 80)
	bgL := pixelAt(left, 95, 80)
	pcL := [3]float64{linearByte[pillarL[0]], linearByte[pillarL[1]], linearByte[pillarL[2]]}
	pcR := [3]float64{linearByte[pillarR[0]], linearByte[pillarR[1]], linearByte[pillarR[2]]}
	bcL := [3]float64{linearByte[bgL[0]], linearByte[bgL[1]], linearByte[bgL[2]]}
	pMid := [3]float64{(1-o.Ratio)*pcL[0] + o.Ratio*pcR[0], (1-o.Ratio)*pcL[1] + o.Ratio*pcR[1], (1-o.Ratio)*pcL[2] + o.Ratio*pcR[2]}
	expected := colorFromLinear([3]float64{0.5*pMid[0] + 0.5*bcL[0], 0.5*pMid[1] + 0.5*bcL[1], 0.5*pMid[2] + 0.5*bcL[2]})
	probe := ProbeReport{Name: "pillar_edge_mixed_pixel", X: 96, Y: 80, Coverage: c, Pixel: [3]uint8{pp.R, pp.G, pp.B}, Expected: [3]uint8{expected.R, expected.G, expected.B}}
	addCovCheck(&probe.Checks, "pillar_area_half", c.Both, 0.5)
	addCovCheck(&probe.Checks, "left_background_area_half", c.LeftOnly, 0.5)
	addCovCheck(&probe.Checks, "no_pending_at_pillar_edge", c.Pending, 0)
	probe.Checks = append(probe.Checks, Check{
		Name: "area_blended_color", OK: nearByte(pp.R, expected.R, 1) && nearByte(pp.G, expected.G, 1) && nearByte(pp.B, expected.B, 1),
		Detail: fmt.Sprintf("actual=%v expected=%v", probe.Pixel, probe.Expected),
	})
	if c.Surfaces != nil {
		probe.Checks = append(probe.Checks, Check{Name: "pillar_surface_area", OK: math.Abs(c.Surfaces["pillar"]-0.5) < 1e-9, Detail: fmt.Sprintf("%.6f", c.Surfaces["pillar"]), Actual: c.Surfaces["pillar"], Want: 0.5})
		probe.Checks = append(probe.Checks, Check{Name: "background_surface_area", OK: math.Abs(c.Surfaces["textured_background"]-0.5) < 1e-9, Detail: fmt.Sprintf("%.6f", c.Surfaces["textured_background"]), Actual: c.Surfaces["textured_background"], Want: 0.5})
	}
	rep.Probes = append(rep.Probes, probe)

	// Probe 2: 40? Actually 50% true black and 50% pending gap in same pixel.
	c = coverageAt(res, 115, 80)
	pp = res.Middle.NRGBAAt(115, 80)
	gapEdgeExpected := colorFromLinear([3]float64{0.5 * linearByte[255], 0, 0.5 * linearByte[255]})
	probe = ProbeReport{Name: "black_adjacent_partial_gap", X: 115, Y: 80, Coverage: c, Pixel: [3]uint8{pp.R, pp.G, pp.B}, Expected: [3]uint8{gapEdgeExpected.R, gapEdgeExpected.G, gapEdgeExpected.B}}
	addCovCheck(&probe.Checks, "true_black_area_half", c.Both, 0.5)
	addCovCheck(&probe.Checks, "partial_pending_area_half", c.Pending, 0.5)
	probe.Checks = append(probe.Checks, Check{
		Name: "partial_gap_not_black", OK: pp.R > 150 && pp.B > 150 && pp.G < 30,
		Detail: fmt.Sprintf("pixel=%v; magenta marker remains in partial pixel", probe.Pixel),
	})
	probe.Checks = append(probe.Checks, Check{
		Name: "partial_gap_color_model", OK: nearByte(pp.R, gapEdgeExpected.R, 1) && nearByte(pp.G, gapEdgeExpected.G, 1) && nearByte(pp.B, gapEdgeExpected.B, 1),
		Detail: fmt.Sprintf("actual=%v expected=%v", probe.Pixel, probe.Expected),
	})
	rep.Probes = append(rep.Probes, probe)

	// Probe 3: fully unresolved gap is the explicit marker, never copied black.
	c = coverageAt(res, 120, 80)
	pp = res.Middle.NRGBAAt(120, 80)
	probe = ProbeReport{Name: "full_pending_gap", X: 120, Y: 80, Coverage: c, Pixel: [3]uint8{pp.R, pp.G, pp.B}, Expected: [3]uint8{255, 0, 255}}
	addCovCheck(&probe.Checks, "full_pending", c.Pending, 1)
	probe.Checks = append(probe.Checks, Check{Name: "gap_marker_color", OK: pp.R == 255 && pp.G == 0 && pp.B == 255, Detail: fmt.Sprintf("pixel=%v", probe.Pixel)})
	rep.Probes = append(rep.Probes, probe)

	// Probe 4: opposite gap boundary resumes known background in the same
	// pixel that is half pending.
	c = coverageAt(res, 127, 80)
	pp = res.Middle.NRGBAAt(127, 80)
	probe = ProbeReport{Name: "gap_right_edge_partial", X: 127, Y: 80, Coverage: c, Pixel: [3]uint8{pp.R, pp.G, pp.B}}
	addCovCheck(&probe.Checks, "right_edge_pending_half", c.Pending, 0.5)
	addCovCheck(&probe.Checks, "right_edge_known_half", c.Both, 0.5)
	probe.Checks = append(probe.Checks, Check{Name: "right_edge_marker_visible", OK: pp.R > 80 && pp.B > 80, Detail: fmt.Sprintf("pixel=%v", probe.Pixel)})
	rep.Probes = append(rep.Probes, probe)

	// Probe 5: plaque strip visible only in the left endpoint after the right
	// endpoint's pillar occludes it. Its middle color must be the left color.
	c = coverageAt(res, 97, 44)
	pp = res.Middle.NRGBAAt(97, 44)
	plaqueL := pixelAt(left, 94, 44)
	probe = ProbeReport{Name: "left_only_surface", X: 97, Y: 44, Coverage: c, Pixel: [3]uint8{pp.R, pp.G, pp.B}, Expected: plaqueL}
	addCovCheck(&probe.Checks, "left_only_full_pixel", c.LeftOnly, 1)
	addCovCheck(&probe.Checks, "no_cross_view_blend", c.Both, 0)
	probe.Checks = append(probe.Checks, Check{
		Name: "retain_left_color", OK: nearByte(pp.R, plaqueL[0], 1) && nearByte(pp.G, plaqueL[1], 1) && nearByte(pp.B, plaqueL[2], 1),
		Detail: fmt.Sprintf("actual=%v left=%v", probe.Pixel, plaqueL),
	})
	rep.Probes = append(rep.Probes, probe)

	for _, p := range rep.Probes {
		for _, ch := range p.Checks {
			rep.Checks = append(rep.Checks, ch)
		}
	}
	rep.Pass = true
	for _, ch := range rep.Checks {
		if !ch.OK {
			rep.Pass = false
		}
	}
	return rep, nil
}

func addCovCheck(checks *[]Check, name string, actual, want float64) {
	*checks = append(*checks, Check{
		Name: name, OK: math.Abs(actual-want) < 1e-9,
		Detail: fmt.Sprintf("actual=%.9f want=%.9f", actual, want),
		Actual: actual, Want: want,
	})
}
