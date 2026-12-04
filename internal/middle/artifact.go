package middle

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"

	"local/lenticular-press/internal/lens"
)

type WriteResult struct {
	Dir    string              `json:"dir"`
	Report *VerificationReport `json:"verification"`
	Lens   *lens.Report        `json:"lens"`
	Files  []string            `json:"files"`
}

// WriteOrder solves one work order, writes the reconstructed view and audit
// images, runs the unchanged physical lenticular pipeline, and writes the
// acceptance report.
func WriteOrder(o *Order, dir string) (*WriteResult, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	report, err := Verify(o)
	if err != nil {
		return nil, err
	}
	res, err := Synthesize(o)
	if err != nil {
		return nil, err
	}

	files := []string{}
	write := func(name string, data []byte) error {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, data, 0o644); err != nil {
			return err
		}
		files = append(files, name)
		return nil
	}
	writeJSON := func(name string, v any) error {
		b, err := json.MarshalIndent(v, "", "  ")
		if err != nil {
			return err
		}
		return write(name, append(b, '\n'))
	}

	orderJSON, err := json.MarshalIndent(o, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := write("workorder.json", append(orderJSON, '\n')); err != nil {
		return nil, err
	}
	if err := write("left_original.png", o.LeftPNG); err != nil {
		return nil, err
	}
	if err := write("right_original.png", o.RightPNG); err != nil {
		return nil, err
	}

	middlePNG, err := encodePNG(res.Middle)
	if err != nil {
		return nil, err
	}
	if err := write("middle_view.png", middlePNG); err != nil {
		return nil, err
	}
	maskPNG, err := encodePNG(res.PendingMask)
	if err != nil {
		return nil, err
	}
	if err := write("pending_coverage_mask.png", maskPNG); err != nil {
		return nil, err
	}
	detailPNG, err := encodePNG(res.DetailProof)
	if err != nil {
		return nil, err
	}
	if err := write("observation_proof_subpixel.png", detailPNG); err != nil {
		return nil, err
	}

	subpixelPrint, err := renderSubpixelPrint(o, res.Middle)
	if err != nil {
		return nil, err
	}
	subpixelPrintPNG, err := encodePNG(subpixelPrint)
	if err != nil {
		return nil, err
	}
	if err := write("lenticular_print_subpixel_audit.png", subpixelPrintPNG); err != nil {
		return nil, err
	}

	coverageMap := image.NewNRGBA(res.Middle.Bounds())
	for _, c := range res.Coverage {
		r := c.Both*46 + c.LeftOnly*52 + c.RightOnly*230 + c.Pending*255
		g := c.Both*204 + c.LeftOnly*152 + c.RightOnly*126 + c.Pending*0
		b := c.Both*113 + c.LeftOnly*219 + c.RightOnly*34 + c.Pending*255
		coverageMap.SetNRGBA(c.X, c.Y, color.NRGBA{R: clampByte(int(mathRound(r))), G: clampByte(int(mathRound(g))), B: clampByte(int(mathRound(b))), A: 255})
	}
	cmPNG, err := encodePNG(coverageMap)
	if err != nil {
		return nil, err
	}
	if err := write("coverage_map.png", cmPNG); err != nil {
		return nil, err
	}
	if err := writeJSON("coverage.json", res.Coverage); err != nil {
		return nil, err
	}
	if err := writeJSON("verification_report.json", report); err != nil {
		return nil, err
	}

	cluster := image.Rect(58, 24, 138, 106)
	if err := writeCrop(dir, "middle_cluster.png", res.Middle, cluster, &files); err != nil {
		return nil, err
	}
	if err := writeSubpixelCrop(dir, "observation_proof_cluster_16x.png", res.DetailProof, cluster, Subsamples, &files); err != nil {
		return nil, err
	}
	if err := writeSubpixelCrop(dir, "lenticular_print_subpixel_cluster_16x.png", subpixelPrint, cluster, Subsamples, &files); err != nil {
		return nil, err
	}

	lensInput := lens.Input{
		Views: []lens.View{
			{Name: "左侧原片", PNG: o.LeftPNG},
			{Name: "补出中间视角", PNG: middlePNG},
			{Name: "右侧原片", PNG: o.RightPNG},
		},
		DPI:      o.Lens.DPI,
		LPI:      o.Lens.LPI,
		Slant:    o.Lens.Slant,
		Phase:    o.Lens.Phase,
		Offset:   o.Lens.Offset,
		Observer: o.Lens.Observer,
	}
	lensReport, err := lens.Process(context.Background(), lensInput)
	if err != nil {
		return nil, err
	}
	if err := write("lenticular_print.png", lensReport.Print); err != nil {
		return nil, err
	}
	if err := write("observation_proof_workbench.png", lensReport.Proof); err != nil {
		return nil, err
	}
	if err := write("lens_aperture.png", lensReport.Aperture); err != nil {
		return nil, err
	}
	if err := writeJSON("lens_metrics.json", lensReport.Metrics); err != nil {
		return nil, err
	}

	printImg, err := decodePNGBytes(lensReport.Print)
	if err == nil {
		if err := writeCrop(dir, "lenticular_print_cluster.png", printImg, cluster, &files); err != nil {
			return nil, err
		}
	}
	proofImg, err := decodePNGBytes(lensReport.Proof)
	if err == nil {
		if err := writeCrop(dir, "observation_proof_workbench_cluster.png", proofImg, cluster, &files); err != nil {
			return nil, err
		}
	}

	return &WriteResult{Dir: dir, Report: report, Lens: &lensReport, Files: files}, nil
}

func mathRound(v float64) float64 {
	return float64(int64(v + 0.5))
}

func decodePNGBytes(data []byte) (image.Image, error) {
	return png.Decode(bytes.NewReader(data))
}

func writeCrop(dir, name string, src image.Image, r image.Rectangle, files *[]string) error {
	dst := image.NewNRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	draw.Draw(dst, dst.Bounds(), src, r.Min, draw.Src)
	data, err := encodePNG(dst)
	if err != nil {
		return err
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return err
	}
	*files = append(*files, name)
	return nil
}

func writeSubpixelCrop(dir, name string, src *image.NRGBA, native image.Rectangle, k int, files *[]string) error {
	r := image.Rect(native.Min.X*k, native.Min.Y*k, native.Max.X*k, native.Max.Y*k)
	dst := image.NewNRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	draw.Draw(dst, dst.Bounds(), src, r.Min, draw.Src)
	data, err := encodePNG(dst)
	if err != nil {
		return err
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return err
	}
	*files = append(*files, name)
	return nil
}
