package lens

import (
	"encoding/binary"
	"hash/crc32"
	"math"
)

func physicalPrint(png []byte, dpi float64) []byte {
	position := 33 // PNG signature and IHDR.
	var chunk [21]byte
	binary.BigEndian.PutUint32(chunk[:4], 9)
	copy(chunk[4:8], "pHYs")
	perMeter := uint32(math.Round(dpi / .0254))
	binary.BigEndian.PutUint32(chunk[8:12], perMeter)
	binary.BigEndian.PutUint32(chunk[12:16], perMeter)
	chunk[16] = 1
	binary.BigEndian.PutUint32(chunk[17:], crc32.ChecksumIEEE(chunk[4:17]))
	result := make([]byte, 0, len(png)+len(chunk))
	result = append(result, png[:position]...)
	result = append(result, chunk[:]...)
	return append(result, png[position:]...)
}

// WithPhysicalDPI inserts a PNG pHYs chunk for the requested print density.
func WithPhysicalDPI(pngData []byte, dpi float64) []byte {
	return physicalPrint(pngData, dpi)
}
