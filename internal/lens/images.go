package lens

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
)

func source(view View) (image.Image, error) {
	cfg, e := png.DecodeConfig(bytes.NewReader(view.PNG))
	if e != nil {
		return nil, fmt.Errorf("视图 %s：%w", view.Name, e)
	}
	if cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 1024 || cfg.Height > 1024 || cfg.Width*cfg.Height > 350000 {
		return nil, fmt.Errorf("视图 %s 超过图像尺寸限制", view.Name)
	}
	img, e := png.Decode(bytes.NewReader(view.PNG))
	if e != nil {
		return nil, fmt.Errorf("视图 %s：%w", view.Name, e)
	}
	if opaque, ok := img.(interface{ Opaque() bool }); !ok || !opaque.Opaque() {
		return nil, fmt.Errorf("视图 %s 必须完全不透明", view.Name)
	}
	return img, nil
}
func readImages(views []View) ([]image.Image, error) {
	images := make([]image.Image, len(views))
	for i, view := range views {
		img, e := source(view)
		if e != nil {
			return nil, e
		}
		if i > 0 && img.Bounds() != images[0].Bounds() {
			return nil, fmt.Errorf("视图 %s 的尺寸与第一张不同", view.Name)
		}
		images[i] = img
	}
	return images, nil
}
