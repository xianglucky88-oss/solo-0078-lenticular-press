package lens

import (
	"bytes"
	"image"
	"image/png"
)

func encode(img image.Image) ([]byte, error) {
	var data bytes.Buffer
	encoder := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := encoder.Encode(&data, img); err != nil {
		return nil, err
	}
	return data.Bytes(), nil
}

// EncodePNG encodes an image with the same deterministic encoder as the main
// lenticular workflow.
func EncodePNG(img image.Image) ([]byte, error) { return encode(img) }
