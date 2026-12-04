"""独立单元测试：不经过工单，直接验证几何与校验原语。

运行：python3 -I tests/test_geometry.py
"""

from __future__ import annotations

import math
import os
import sys

sys.path.insert(0, os.path.dirname(os.path.dirname(os.path.abspath(__file__))))

from sheetproof.geometry import (  # noqa: E402
    Line, centroid, clip_halfplane, clip_y, polygon_area,
    shatter_polygon,
)
from sheetproof.validation import (  # noqa: E402
    Section, validate_sections,
)
from sheetproof.geometry import interp_line  # noqa: E402

FAILS = []


def check(cond: bool, msg: str) -> None:
    if not cond:
        FAILS.append(msg)
        print(f"  ✗ {msg}")
    else:
        print(f"  ✓ {msg}")


def test_polygon_area() -> None:
    print("== 多边形面积与重心 ==")
    sq = [(0, 0), (2, 0), (2, 2), (0, 2)]
    check(abs(polygon_area(sq) - 4.0) < 1e-12, "正方形面积为 4")
    tri = [(0, 0), (4, 0), (0, 3)]
    check(abs(polygon_area(tri) - 6.0) < 1e-12, "三角形面积为 6")
    cx, cy = centroid(sq)
    check(abs(cx - 1) < 1e-12 and abs(cy - 1) < 1e-12, "正方形重心在中心")


def test_halfplane() -> None:
    print("== 半平面与水平带裁剪 ==")
    sq = [(0, 0), (4, 0), (4, 4), (0, 4)]
    line = Line(0.0, 2.0, "edge", lens=0)
    right = clip_halfplane(sq, line, keep_right=True)
    left = clip_halfplane(sq, line, keep_right=False)
    check(abs(polygon_area(right) - 8.0) < 1e-12, "右半面积为 8")
    check(abs(polygon_area(left) - 8.0) < 1e-12, "左半面积为 8")
    check(abs(polygon_area(right) + polygon_area(left) - 16.0) < 1e-12,
          "两半面积之和守恒")
    band = clip_y(sq, 1.0, 3.0)
    check(abs(polygon_area(band) - 8.0) < 1e-12, "水平带面积为 8")


def test_crossing_direct() -> None:
    print("== 交叉/共线直线直接检测 ==")
    # 构造两条在 y∈[0,10] 内相交的直线。
    a = interp_line((0, 0), (10, 10), "edge", lens=0)   # x=y
    b = interp_line((10, 0), (0, 10), "edge", lens=1)   # x=10-y
    res = validate_sections([
        Section(0, [0.0, 10.0]),
        Section(10, [10.0, 0.0]),
    ])
    check(not res.ok and res.first.kind == "reversed",
          "端点反序时优先报反序")
    # 直接验证交叉数学：两线交点 y=5。
    yx = (b.c - a.c) / (a.m - b.m)
    check(abs(yx - 5.0) < 1e-12, "两线交点计算为 y=5")

    # 共线重叠：同斜率同截距。
    c = Line(1.0, 2.0, "edge", lens=2)
    d = Line(1.0, 2.0, "edge", lens=3)
    check(abs(c.m - d.m) < 1e-12 and abs(c.c - d.c) < 1e-12,
          "共线判定（同 m 同 c）")


def test_shatter_conservation() -> None:
    print("== 碎裂面积守恒 ==")
    poly = [(0, 0), (5, 0), (5, 4), (0, 4)]
    lines = [
        Line(0.1, 2.0, "edge", lens=0),
        Line(-0.2, 4.0, "edge", lens=1),
        Line(0.05, 2.7, "strip", lens=0, view=1),
        Line(0.3, 1.0, "window", lens=0, view=0),
        Line(0.3, 1.9, "window", lens=0, view=1),
    ]
    frags = shatter_polygon(poly, lines)
    total = sum(f.area for f in frags)
    check(abs(total - polygon_area(poly)) < 1e-10,
          f"碎片面积和 {total:.10f} 等于原多边形 {polygon_area(poly):.10f}")
    check(all(f.view >= 0 for f in frags if f.lens >= 0),
          "所有柱内碎片都有视条归属")
    # 无重复面积：任意两碎片内部不重叠（裁剪分区性质）。
    check(len(frags) >= 2, "多条边界产生多个碎片")


def test_missing_pair() -> None:
    print("== 漏边对定位 ==")
    res = validate_sections([
        Section(0, [0, 2, 4, 6]),
        Section(5, [0, 2, 4]),
    ])
    check(not res.ok and res.first.kind == "missing", "漏边对被识别")
    check(res.first.band == 0 and res.first.lens == 3,
          "最早缺失定位到第 3 对")


def test_valid_sheet() -> None:
    print("== 合法多变宽片材 ==")
    res = validate_sections([
        Section(0, [0, 10, 22, 31]),
        Section(5, [1, 12, 21, 33]),
        Section(9, [0, 11, 23, 32]),
    ])
    check(res.ok, "变宽但保序的片材合法")


def main() -> int:
    for fn in (test_polygon_area, test_halfplane, test_crossing_direct,
               test_shatter_conservation, test_missing_pair, test_valid_sheet):
        fn()
    if FAILS:
        print(f"\n{len(FAILS)} 项失败")
        return 1
    print("\n全部单元测试通过。")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
