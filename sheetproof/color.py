"""颜色与视图合成。

印样与实体校样都在线性光（sRGB 解码后）上按真实面积权重叠加，最后
再编码回 sRGB。没有外部图像时使用确定性的高区分度视图像色板，每个
视图在每个像素的颜色由视图索引与像素坐标决定，便于肉眼核对串扰。
"""

from __future__ import annotations

import math

# 8 个高区分度基色（sRGB），覆盖最多 8 视图。
VIEW_PALETTE = [
    (230, 25, 45),    # 红
    (30, 90, 220),    # 蓝
    (25, 170, 70),    # 绿
    (240, 200, 30),   # 黄
    (160, 40, 200),   # 紫
    (20, 190, 200),   # 青
    (240, 130, 20),   # 橙
    (240, 240, 240),  # 白
]


def srgb_to_linear(c: float) -> float:
    c /= 255.0
    return c / 12.92 if c <= 0.04045 else ((c + 0.055) / 1.055) ** 2.4


def linear_to_srgb(c: float) -> int:
    c = min(1.0, max(0.0, c))
    if c <= 0.0031308:
        v = c * 12.92
    else:
        v = 1.055 * c ** (1 / 2.4) - 0.055
    return int(round(v * 255))


def view_color(view: int, px: int, py: int) -> tuple[int, int, int]:
    """确定性合成视图颜色：基色随像素做轻微明暗梯度。"""
    base = VIEW_PALETTE[view % len(VIEW_PALETTE)]
    shade = 0.82 + 0.18 * (0.5 + 0.5 * math.sin(
        (px * 0.37 + py * 0.21 + view * 1.7)))
    return tuple(min(255, max(0, int(round(c * shade)))) for c in base)


def composite(weights: list[float], px: int, py: int
              ) -> tuple[int, int, int]:
    """按面积权重在线性光空间混合各视图颜色。"""
    lin = [0.0, 0.0, 0.0]
    total = sum(weights)
    if total <= 0:
        return 0, 0, 0
    for view, w in enumerate(weights):
        if w <= 0:
            continue
        sr, sg, sb = view_color(view, px, py)
        lin[0] += srgb_to_linear(sr) * w
        lin[1] += srgb_to_linear(sg) * w
        lin[2] += srgb_to_linear(sb) * w
    return (linear_to_srgb(lin[0] / total),
            linear_to_srgb(lin[1] / total),
            linear_to_srgb(lin[2] / total))


def grayscale(weight: float) -> tuple[int, int, int]:
    v = linear_to_srgb(min(1.0, max(0.0, weight)))
    return v, v, v
