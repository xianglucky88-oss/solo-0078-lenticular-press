package lens

import (
	"image"
	"image/color"
	"math"
)

// ObservationConfig describes the fixed whole-paper lenticular geometry used
// when re-checking an assembled raster made from split print files.
type ObservationConfig struct {
	DPI      float64
	LPI      float64
	Slant    float64
	Phase    float64
	Offset   float64
	Observer int
	Views    int
}

type observationError string

func (e observationError) Error() string { return string(e) }

func errInvalidObservation(message string) error { return observationError(message) }

// ObservePrint renders the observation proof for an already composed print
// raster. It never rewrites or re-weaves the print pixels.
func ObservePrint(print image.Image, cfg ObservationConfig) (proof, aperture *image.NRGBA, err error) {
	if print == nil {
		return nil, nil, observationError("缺少待观察的印刷像素")
	}
	if cfg.DPI < 72 || cfg.DPI > 2400 || cfg.LPI < 5 || cfg.LPI > 240 || cfg.DPI/cfg.LPI < 2 || cfg.DPI/cfg.LPI > 80 {
		return nil, nil, observationError("打印分辨率或柱镜节距超出范围")
	}
	if cfg.Slant < -45 || cfg.Slant > 45 || cfg.Phase < -1 || cfg.Phase > 1 || cfg.Offset < -.5 || cfg.Offset > .5 {
		return nil, nil, observationError("斜角、位相或观察偏移超出范围")
	}
	if cfg.Views < 2 || cfg.Views > 8 || cfg.Observer < 0 || cfg.Observer >= cfg.Views {
		return nil, nil, observationError("观察视图不存在")
	}
	bounds := print.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	if width < 1 || height < 1 {
		return nil, nil, observationError("观察校样尺寸无效")
	}
	grid := physical(Input{DPI: cfg.DPI, LPI: cfg.LPI, Slant: cfg.Slant, Phase: cfg.Phase})
	grid.views = cfg.Views
	proof = image.NewNRGBA(image.Rect(0, 0, width, height))
	aperture = image.NewNRGBA(image.Rect(0, 0, width, height))
	row := make([]pixel, width)
	window := make([]float64, width)
	radius := int(math.Ceil(.5 / grid.ax))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			row[x].color = into(print.At(bounds.Min.X+x, bounds.Min.Y+y))
			window[x] = coverage(grid, x, y, cfg.Offset)[cfg.Observer]
		}
		proofRow(proof, aperture, y, row, window, radius)
	}
	return proof, aperture, nil
}

type integral struct {
	sum   linear
	light float64
}

func proofRow(target, aperture *image.NRGBA, y int, row []pixel, window []float64, radius int) {
	prefix := make([]integral, len(row)+1)
	for x, p := range row {
		prefix[x+1] = prefix[x]
		w := window[x]
		prefix[x+1].light += w
		plus(&prefix[x+1].sum, p.color, w)
		q := uint8(math.Round(255 * max(0, min(1, w))))
		aperture.SetNRGBA(x, y, color.NRGBA{R: q, G: q, B: q, A: 255})
	}
	for x := range row {
		lo, hi := max(0, x-radius), min(len(row), x+radius+1)
		total := prefix[hi].light - prefix[lo].light
		if total <= 1e-12 {
			continue
		}
		var blend linear
		for c := range blend {
			blend[c] = (prefix[hi].sum[c] - prefix[lo].sum[c]) / total
		}
		target.SetNRGBA(x, y, colorOf(blend))
	}
}
