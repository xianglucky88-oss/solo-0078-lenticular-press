package lens

import (
	"image"
	"image/color"
)

// 本文件为 internal/calib 的实测响应校准提供只读桥接：
// 校准只读取原稿视图与坐标约定，绝不修改/重织送印印样。

// ValidateInput 校验项目参数。
func ValidateInput(in Input) error { return validate(in) }

// DecodeViews 解码并校验全部视图 PNG，返回与 Input.Views 同序的图像。
func DecodeViews(in Input) ([]image.Image, error) { return readImages(in.Views) }

// LinearColor 把 color.Color 转到 sRGB 对应的线性光 RGB。
func LinearColor(c color.Color) [3]float64 { return [3]float64(into(c)) }

// EncodePNG 编码图像为 PNG 字节。
func EncodePNG(img image.Image) ([]byte, error) { return encode(img) }

// LinearToSRGB 把线性光通道编码为 8 位 sRGB。
func LinearToSRGB(v float64) uint8 { return linearToSRGB(v) }

// PhaseAx 返回指定项目网格在 x 方向的相位增量（每像素柱周期数），
// 供校准观察积分确定邻域半径，与 Process 中 radius 取法一致。
func PhaseAx(in Input) float64 { return physical(in).ax }

// CoverageWeights 返回指定像素在观察偏移 shift 下的各视图面积权重，
// 供校准几何与既有像素相交面积实现做一致性核对。
func CoverageWeights(in Input, x, y int, shift float64) Weights {
	return coverage(physical(in), x, y, shift)
}
