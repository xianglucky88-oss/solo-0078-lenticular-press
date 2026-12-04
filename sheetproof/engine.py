"""像素碎裂与渲染引擎。

流程（每个像素）：
  1. 找出与像素竖直范围相交的测量截段，用截面横线把像素切成水平块；
  2. 每个水平块用该截段的柱边、视条边、观察窗边逐条半平面裁剪；
  3. 碎片按重心归属 (柱, 印刷视条, 观察窗)，面积用鞋带公式真实累计；
  4. 印样只依赖视条归属；实体校样只让同位置（同视条索引）的印刷分量
     透过观察窗，明暗与串入权重全部来自交集面积。

所有计算在原图连续坐标系进行，像素是轴对齐矩形，因此半柱、跨柱、
跨截面的像素都走同一条代码路径，不存在取整或漏算。
"""

from __future__ import annotations

from dataclasses import dataclass, field

from .geometry import EPS, Fragment, clip_y, polygon_area, shatter_polygon
from .sheet import Frame, Sheet, lines_for_band


@dataclass
class PixelLedger:
    px: int
    py: int
    area: float = 0.0
    # (lens, view) -> 印样真实面积
    print_area: dict[tuple[int, int], float] = field(default_factory=dict)
    # window 视图索引 -> 该窗下各印刷视条的透过面积
    window_area: dict[int, dict[int, float]] = field(default_factory=dict)
    fragments: list[Fragment] = field(default_factory=list)

    def print_share(self, views: int) -> list[float]:
        out = [0.0] * views
        for (_, view), area in self.print_area.items():
            if 0 <= view < views:
                out[view] += area
        total = sum(out)
        return [w / total for w in out] if total > EPS else out

    def window_weights(self, views: int) -> list[float]:
        """各观察窗在该像素上的采光份额（和 <= 1，余量即遮挡）。"""
        out = [0.0] * views
        for win, parts in self.window_area.items():
            if 0 <= win < views:
                out[win] += sum(parts.values())
        total = self.area
        return [w / total for w in out] if total > EPS else out

    def proof_mix(self, views: int) -> list[float]:
        """实体校样：透过观察窗的光按印刷视条归集，串扰保留。"""
        mixed = [0.0] * views
        for parts in self.window_area.values():
            for view, area in parts.items():
                if 0 <= view < views:
                    mixed[view] += area
        total = sum(mixed)
        return [w / total for w in mixed] if total > EPS else mixed


@dataclass
class RenderResult:
    width: int
    height: int
    frame: Frame
    views: int
    ledgers: list[list[PixelLedger]]
    total_area: float
    print_totals: list[float]
    window_totals: list[float]
    proof_totals: list[float]

    def frame_area(self) -> float:
        return (self.frame.x1 - self.frame.x0) * \
               (self.frame.y1 - self.frame.y0)

    def conservation_error(self) -> float:
        expected = self.frame_area()
        return abs(self.total_area - expected) / expected if expected else 0.0

    def pixel_error(self, px: int, py: int, sx: float, sy: float) -> float:
        ledger = self.ledgers[py][px]
        return abs(ledger.area - sx * sy) / (sx * sy)


def render(sheet: Sheet, width: int, height: int) -> RenderResult:
    if not sheet.valid.ok:
        raise ValueError("片材非法，拒绝渲染（应保留旧印样）")
    frame = sheet.frame
    sx = (frame.x1 - frame.x0) / width
    sy = (frame.y1 - frame.y0) / height
    views = sheet.views

    ledgers: list[list[PixelLedger]] = []
    grand = 0.0
    print_totals = [0.0] * views
    window_totals = [0.0] * views
    proof_totals = [0.0] * views

    for py in range(height):
        row: list[PixelLedger] = []
        y_lo = frame.y0 + py * sy
        y_hi = y_lo + sy
        for px in range(width):
            x_lo = frame.x0 + px * sx
            x_hi = x_lo + sx
            ledger = PixelLedger(px, py)
            square = [(x_lo, y_lo), (x_hi, y_lo),
                      (x_hi, y_hi), (x_lo, y_hi)]
            for band in sheet.bands:
                if band.y1 <= y_lo + EPS or band.y0 >= y_hi - EPS:
                    continue
                piece = clip_y(square, max(y_lo, band.y0),
                               min(y_hi, band.y1))
                if polygon_area(piece) <= EPS:
                    continue
                lines = lines_for_band(band, frame)
                for frag in shatter_polygon(piece, lines):
                    if frag.area <= EPS:
                        continue
                    ledger.fragments.append(frag)
                    key = (frag.lens, frag.view)
                    ledger.print_area[key] = \
                        ledger.print_area.get(key, 0.0) + frag.area
                    if frag.window >= 0:
                        parts = ledger.window_area.setdefault(
                            frag.window, {})
                        parts[frag.view] = \
                            parts.get(frag.view, 0.0) + frag.area
            ledger.area = sum(ledger.print_area.values())
            grand += ledger.area
            for (_, view), area in ledger.print_area.items():
                if 0 <= view < views:
                    print_totals[view] += area
            for win, parts in ledger.window_area.items():
                if 0 <= win < views:
                    window_totals[win] += sum(parts.values())
                    for view, area in parts.items():
                        if 0 <= view < views:
                            proof_totals[view] += area
            row.append(ledger)
        ledgers.append(row)

    return RenderResult(width, height, frame, views, ledgers, grand,
                        print_totals, window_totals, proof_totals)
