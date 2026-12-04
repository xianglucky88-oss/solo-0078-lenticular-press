"""片材模型：柱边、视条与观察窗在每个截段内的直线族。

同一件片材同时服务印样与实体校样：
  * 柱边：相邻横截面的同序实测点连成一条直线（两次实测连边）；
  * 视条：每根柱按当地柱宽（随 y 变化）等分成 K 个印刷分量；
  * 观察窗：宽度取当地一个视条宽，位置由每截面的窗相位给出，可独立于
    柱边倾斜，因此能与视条边向相反方向切开同一个像素。
图幅切边上的半柱不做任何对称假设，直接由图幅边界裁剪得到实际宽度，
相位仍按所属柱的连续周期计算。
"""

from __future__ import annotations

import math
from dataclasses import dataclass

from .geometry import EPS, Line, interp_line
from .validation import Section, validate_sections, ValidationResult


@dataclass
class Frame:
    x0: float
    x1: float
    y0: float
    y1: float


@dataclass
class Band:
    index: int
    y0: float
    y1: float
    edge_lines: list[Line]       # 实测柱边，lens = 边右侧柱索引
    strip_lines: list[Line]      # 视条边（含柱边本身，见 build_sheet）
    window_lines: list[Line]     # 观察窗边界
    lens_count: int


@dataclass
class Sheet:
    sections: list[Section]
    frame: Frame
    views: int
    bands: list[Band]
    # 每截面观察窗相位（以视条宽为单位，0..views），按柱给出。
    window_phase: list[list[float]]
    valid: ValidationResult

    def band_at(self, y: float) -> Band:
        for band in self.bands:
            if band.y0 - EPS <= y <= band.y1 + EPS:
                return band
        return self.bands[-1] if y > self.bands[-1].y1 else self.bands[0]

    def lens_width(self, lens: int, y: float) -> float:
        """当地柱宽：两侧柱边在高度 y 处的 x 距离。"""
        band = self.band_at(y)
        edges = band.edge_lines
        if lens < 0 or lens >= band.lens_count:
            return 0.0
        return edges[lens + 1].x_at(y) - edges[lens].x_at(y)


def build_sheet(sections: list[Section], frame: Frame, views: int,
                window_phase: list[list[float]] | None = None
                ) -> Sheet:
    valid = validate_sections(sections)
    bands: list[Band] = []
    n_edges = len(sections[0].edges)
    lens_count = n_edges - 1

    if window_phase is None:
        # 默认观察窗对准 0 号视条。
        window_phase = [[0.0] * lens_count for _ in sections]

    # 非法片材不构建任何截段：调用方凭 valid 拒绝并保留旧印样。
    if not valid.ok:
        return Sheet(sections, frame, views, bands, window_phase, valid)

    # 图幅可能超出首末实测截面：用最外侧截面的边水平延伸到图幅边界，
    # 保证图幅切边的半柱也有完整覆盖、实际宽度与相位。
    extended = list(sections)
    extended_phase = [list(row) for row in window_phase]
    if frame.y0 < sections[0].y:
        extended.insert(0, Section(frame.y0, list(sections[0].edges)))
        extended_phase.insert(0, list(window_phase[0]))
    if frame.y1 > sections[-1].y:
        extended.append(Section(frame.y1, list(sections[-1].edges)))
        extended_phase.append(list(window_phase[-1]))
    sections = extended
    window_phase = extended_phase

    for s in range(len(sections) - 1):
        lo, hi = sections[s], sections[s + 1]
        edge_lines = [
            interp_line((lo.edges[i], lo.y), (hi.edges[i], hi.y),
                        "edge", lens=i)
            for i in range(n_edges)]

        # 视条边：每根柱内 K-1 条内部分割线，端点按当地柱宽线性插值，
        # 因此在截段内仍是直线，且严格落在柱边之间。
        strip_lines: list[Line] = []
        for lens in range(lens_count):
            left0, left1 = lo.edges[lens], hi.edges[lens]
            w0 = lo.edges[lens + 1] - left0
            w1 = hi.edges[lens + 1] - left1
            for k in range(1, views):
                p0 = (left0 + w0 * k / views, lo.y)
                p1 = (left1 + w1 * k / views, hi.y)
                strip_lines.append(interp_line(p0, p1, "strip",
                                               lens=lens, view=k))

        # 观察窗边界：每柱 K 个窗，每窗宽 = 当地一个视条宽。
        # window_phase 给出 0 号窗左边界的相位（视条宽单位），其余窗按
        # 当地周期依次排列；窗边界独立连成直线，可与视条边反向倾斜。
        window_lines: list[Line] = []
        for lens in range(lens_count):
            left0, left1 = lo.edges[lens], hi.edges[lens]
            sw0 = (lo.edges[lens + 1] - left0) / views
            sw1 = (hi.edges[lens + 1] - left1) / views
            ph0 = window_phase[s][lens]
            ph1 = window_phase[s + 1][lens]
            base0 = left0 + ph0 * sw0
            base1 = left1 + ph1 * sw1
            for k in range(views):
                # 第 k 个窗的左、右边界；view 标签即该窗对应的观察视图。
                l0 = (base0 + k * sw0, lo.y)
                l1 = (base1 + k * sw1, hi.y)
                r0 = (base0 + (k + 1) * sw0, lo.y)
                r1 = (base1 + (k + 1) * sw1, hi.y)
                window_lines.append(interp_line(l0, l1, "window",
                                                lens=lens, view=k))
                window_lines.append(interp_line(r0, r1, "window",
                                                lens=lens, view=k + 1))
        bands.append(Band(s, lo.y, hi.y, edge_lines, strip_lines,
                          window_lines, lens_count))

    return Sheet(sections, frame, views, bands, window_phase, valid)


def lines_for_band(band: Band, frame: Frame) -> list[Line]:
    """一个截段内参与像素碎裂的全部边界。

    图幅切边上的半柱：最外侧实测柱边之外仍按边柱的当地柱宽外推视条，
    归属给 0 号或末号柱；观察窗只在实测柱范围内存在，半柱的窗外部分
    自然计入印样但不计入实体校样采光。
    """
    lines = list(band.edge_lines) + list(band.strip_lines) + list(band.window_lines)
    lines.extend(_outer_strip_lines(band, frame))
    return lines


def _outer_strip_lines(band: Band, frame: Frame) -> list[Line]:
    """为左右两侧图幅半柱外推视条边（直线，斜率沿用边柱当地斜率）。

    视条索引按柱内周期循环，因此图幅边的半柱保留自己的实际宽度与相位，
    不假设任何对称补偿。
    """
    out: list[Line] = []
    views = _views_of(band)
    for side in ("left", "right"):
        if side == "left":
            edge = band.edge_lines[0]
            neighbor = band.edge_lines[1]
            lens = 0
        else:
            edge = band.edge_lines[-1]
            neighbor = band.edge_lines[-2]
            lens = band.lens_count - 1
        pitch0 = max(EPS, abs(neighbor.x_at(band.y0) - edge.x_at(band.y0)))
        span = (edge.x_at(band.y0) - frame.x0 if side == "left"
                else frame.x1 - edge.x_at(band.y0))
        count = int(math.ceil(max(0.0, span) / pitch0)) + 1
        for k in range(1, count * views + 1):
            frac = k / views
            d0 = frac * abs(neighbor.x_at(band.y0) - edge.x_at(band.y0))
            d1 = frac * abs(neighbor.x_at(band.y1) - edge.x_at(band.y1))
            if side == "left":
                p0 = (edge.x_at(band.y0) - d0, band.y0)
                p1 = (edge.x_at(band.y1) - d1, band.y1)
                view = (-k) % views
            else:
                p0 = (edge.x_at(band.y0) + d0, band.y0)
                p1 = (edge.x_at(band.y1) + d1, band.y1)
                view = k % views
            line = interp_line(p0, p1, "strip", lens=lens, view=view)
            # 线在截段整个 y 范围内可能穿过图幅即保留（端点在截段边界）。
            y_lo, y_hi = band.y0, band.y1
            if min(line.x_at(y_lo), line.x_at(y_hi)) < frame.x1 and \
                    max(line.x_at(y_lo), line.x_at(y_hi)) > frame.x0:
                out.append(line)
    return out


def _views_of(band: Band) -> int:
    # strip_lines 每柱 views-1 条，加 1 即每柱视条数。
    per_lens = len(band.strip_lines) // max(1, band.lens_count)
    return per_lens + 1
