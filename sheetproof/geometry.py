"""连续斜柱镜片与离散像素的几何原语。

所有边界在单个测量截段（两相邻实测横截面之间）内都是直线，可写成
``x = m*y + c``。像素先被测量截面横线切开，再被柱边、视条边和观察窗边
逐条做半平面裁剪；每个裁出的碎片用重心重新归属，天然杜绝漏算与重复算。
"""

from __future__ import annotations

import math
from dataclasses import dataclass

EPS = 1e-12


@dataclass(frozen=True)
class Line:
    """边界线 x = m*y + c，kind 区分归属。"""

    m: float
    c: float
    kind: str          # "edge" | "strip" | "window"
    lens: int = -1     # edge/strip/window 所属柱（从 0 开始）
    view: int = -1     # strip 右视条索引，或 window 对应视图索引

    def x_at(self, y: float) -> float:
        return self.m * y + self.c


@dataclass
class Fragment:
    polygon: list[tuple[float, float]]
    area: float
    lens: int
    view: int          # 印刷视条索引（0..K-1）
    window: int = -1   # 重心落在哪个观察窗内，-1 表示无窗覆盖


def polygon_area(poly: list[tuple[float, float]]) -> float:
    """鞋带公式；像素单位下面积即真实面积（像素边长 1）。"""
    if len(poly) < 3:
        return 0.0
    total = 0.0
    for i, (x1, y1) in enumerate(poly):
        x2, y2 = poly[(i + 1) % len(poly)]
        total += x1 * y2 - x2 * y1
    return abs(total) * 0.5


def centroid(poly: list[tuple[float, float]]) -> tuple[float, float]:
    a = polygon_area(poly)
    if a <= EPS:
        xs = [p[0] for p in poly]
        ys = [p[1] for p in poly]
        return sum(xs) / len(xs), sum(ys) / len(ys)
    cx = cy = 0.0
    for i, (x1, y1) in enumerate(poly):
        x2, y2 = poly[(i + 1) % len(poly)]
        cross = x1 * y2 - x2 * y1
        cx += (x1 + x2) * cross
        cy += (y1 + y2) * cross
    return cx / (6 * a), cy / (6 * a)


def clip_halfplane(poly: list[tuple[float, float]], line: Line,
                   keep_right: bool) -> list[tuple[float, float]]:
    """保留 x >= m*y+c（keep_right=True）或 x <= m*y+c 的一侧。"""
    if len(poly) < 3:
        return []
    out: list[tuple[float, float]] = []

    def inside(p: tuple[float, float]) -> bool:
        d = p[0] - (line.m * p[1] + line.c)
        return d >= -EPS if keep_right else d <= EPS

    prev = poly[-1]
    prev_in = inside(prev)
    for cur in poly:
        cur_in = inside(cur)
        if cur_in != prev_in:
            # 参数化 prev + t*(cur-prev)，解 x - m*y - c = 0
            dx, dy = cur[0] - prev[0], cur[1] - prev[1]
            denom = dx - line.m * dy
            t = (line.m * prev[1] + line.c - prev[0]) / denom
            t = min(1.0, max(0.0, t))
            out.append((prev[0] + t * dx, prev[1] + t * dy))
        if cur_in:
            out.append(cur)
        prev, prev_in = cur, cur_in
    return _dedup(out)


def _dedup(poly: list[tuple[float, float]]) -> list[tuple[float, float]]:
    if not poly:
        return poly
    clean = [poly[0]]
    for p in poly[1:]:
        if abs(p[0] - clean[-1][0]) > EPS or abs(p[1] - clean[-1][1]) > EPS:
            clean.append(p)
    if len(clean) > 1 and abs(clean[0][0] - clean[-1][0]) <= EPS and \
            abs(clean[0][1] - clean[-1][1]) <= EPS:
        clean.pop()
    return clean


def clip_y(poly: list[tuple[float, float]], y0: float, y1: float
           ) -> list[tuple[float, float]]:
    """裁到水平带 [y0, y1]。"""
    out = poly
    for bound, keep_above in ((y0, True), (y1, False)):
        kept: list[tuple[float, float]] = []
        if not out:
            return []
        prev = out[-1]
        prev_in = prev[1] >= bound - EPS if keep_above else prev[1] <= bound + EPS
        for cur in out:
            cur_in = cur[1] >= bound - EPS if keep_above else cur[1] <= bound + EPS
            if cur_in != prev_in:
                t = (bound - prev[1]) / (cur[1] - prev[1])
                t = min(1.0, max(0.0, t))
                kept.append((prev[0] + t * (cur[0] - prev[0]), bound))
            if cur_in:
                kept.append(cur)
            prev, prev_in = cur, cur_in
        out = _dedup(kept)
    return out


def interp_line(p0: tuple[float, float], p1: tuple[float, float],
                kind: str, lens: int = -1, view: int = -1) -> Line:
    """过两个实测点 (x,y) 构造直线；y 相同则为竖直线 m=0。"""
    y0, y1 = p0[1], p1[1]
    if abs(y1 - y0) <= EPS:
        return Line(0.0, p0[0], kind, lens, view)
    m = (p1[0] - p0[0]) / (y1 - y0)
    c = p0[0] - m * y0
    return Line(m, c, kind, lens, view)


def shatter_polygon(poly: list[tuple[float, float]],
                    lines: list[Line]) -> list[Fragment]:
    """用一组半平面边界把任意凸多边形切成碎片。

    每条线左右两侧各保留一份并递归裁剪；切完后按重心判定 (柱, 视条,
    观察窗)。碎片面积之和恒等于输入多边形面积。
    """
    pieces = [poly]
    for line in lines:
        nxt: list[list[tuple[float, float]]] = []
        for piece in pieces:
            left = clip_halfplane(piece, line, keep_right=False)
            right = clip_halfplane(piece, line, keep_right=True)
            if polygon_area(left) > EPS:
                nxt.append(left)
            if polygon_area(right) > EPS:
                nxt.append(right)
        pieces = nxt
        if not pieces:
            break

    fragments: list[Fragment] = []
    for piece in pieces:
        area = polygon_area(piece)
        if area <= EPS:
            continue
        cx, cy = centroid(piece)
        lens = view = window = -1
        best_edge = best_strip = best_window = None
        best_outer_strip = None
        for line in lines:
            xv = line.x_at(cy)
            if xv <= cx + EPS:
                if line.kind == "edge" and (best_edge is None or xv > best_edge.x_at(cy)):
                    best_edge = line
                elif line.kind == "strip":
                    # 同柱视条之间取最近；图幅外推线先单独记录。
                    if best_edge is not None and line.lens == best_edge.lens:
                        if best_strip is None or xv > best_strip.x_at(cy):
                            best_strip = line
                    if best_edge is None and (best_outer_strip is None or
                                              xv > best_outer_strip.x_at(cy)):
                        best_outer_strip = line
        if best_edge is not None:
            lens = best_edge.lens
            # 0 号视条从柱左边开始，其左侧无视条线，默认归属 view 0。
            view = 0
            if best_strip is not None:
                view = best_strip.view
        elif best_outer_strip is not None:
            # 图幅切边半柱：无实测柱边在重心左侧，外推视条自带柱与相位。
            lens = best_outer_strip.lens
            view = best_outer_strip.view
        # 观察窗在柱身份确定后，于同柱窗边中取重心左侧最近者。
        if lens >= 0:
            for line in lines:
                if line.kind != "window" or line.lens != lens:
                    continue
                xv = line.x_at(cy)
                if xv <= cx + EPS and (best_window is None or
                                       xv > best_window.x_at(cy)):
                    best_window = line
            if best_window is not None:
                # 窗边 view 标签为其右窗序号；K 个窗序号循环到 0..K-1。
                n_views = _window_count(lines, lens)
                window = best_window.view % n_views if n_views else -1
        fragments.append(Fragment(piece, area, lens, view, window))
    return fragments


def _window_count(lines: list[Line], lens: int) -> int:
    tags = {ln.view for ln in lines if ln.kind == "window" and ln.lens == lens}
    if not tags:
        return 0
    return max(tags)


def shatter_pixel(px: int, py: int, lines: list[Line]) -> list[Fragment]:
    square = [(float(px), float(py)), (float(px + 1), float(py)),
              (float(px + 1), float(py + 1)), (float(px), float(py + 1))]
    return shatter_polygon(square, lines)


def line_sign_at(line: Line, x: float, y: float) -> float:
    """正：点在线右侧；负：左侧。"""
    return x - line.x_at(y)
