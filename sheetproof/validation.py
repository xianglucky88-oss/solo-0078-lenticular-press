"""工单合法性校验。

三类非法片材，按“最早出问题”的顺序报告：
  1. reversed  反序：同一截段内柱边位置从左到右不再递增；
  2. missing   漏边对：相邻横截面柱边数量不一致，无法成对连接；
  3. crossing  交叉：同一截段内两根柱边直线相交（含共线重叠）。
判定按截段从上到下、截段内按柱索引从左到右扫描，因此返回的第一个
缺陷即最早出现问题的柱与截段。
"""

from __future__ import annotations

import math
from dataclasses import dataclass, field

from .geometry import EPS, Line, interp_line

TOL = 1e-9


@dataclass
class Section:
    y: float
    edges: list[float]  # 从左到右实测柱边 x 坐标


@dataclass
class Defect:
    kind: str           # reversed | missing | crossing
    band: int           # 出问题的截段（截面 s 与 s+1 之间），从 0 开始
    lens: int           # 相关柱/边索引，从 0 开始
    detail: str


@dataclass
class ValidationResult:
    ok: bool
    defects: list[Defect] = field(default_factory=list)

    @property
    def first(self) -> Defect | None:
        return self.defects[0] if self.defects else None


def validate_sections(sections: list[Section]) -> ValidationResult:
    defects: list[Defect] = []
    if len(sections) < 2:
        return ValidationResult(False, [
            Defect("missing", 0, 0, "至少需要两个实测横截面")])

    # 先做每个截面内部的反序检查（截面 s 自身的问题归入其上方截段 s-1，
    # 首截面问题归入截段 0），保证扫描顺序即时间顺序。
    ordered_y = all(sections[i + 1].y > sections[i].y + EPS
                    for i in range(len(sections) - 1))
    if not ordered_y:
        defects.append(Defect("reversed", 0, 0,
                              "横截面 y 坐标必须严格递增"))
        return ValidationResult(False, defects)

    # 每个截面自身的反序先独立检查。截面 s 是截段 s-1 的上界、截段 s 的
    # 下界；内部截面缺陷归入其下方截段 s（连边从该截面继续向上），首截面
    # 没有下方截段，归入截段 0。
    for s, sec in enumerate(sections):
        rev_idx = _first_reversed(sec.edges)
        if rev_idx >= 0:
            band = min(s, len(sections) - 2)
            defects.append(Defect(
                "reversed", band, max(0, rev_idx - 1),
                f"截面 y={sec.y:g} 第 {rev_idx} 条柱边相对前一边反序"))
            return ValidationResult(False, defects)

    for s in range(len(sections) - 1):
        lo, hi = sections[s], sections[s + 1]
        band = s

        # 1) 漏边对：相邻截面柱边数不一致。
        if len(lo.edges) != len(hi.edges):
            short = min(len(lo.edges), len(hi.edges))
            defects.append(Defect(
                "missing", band, short,
                f"截面 y={lo.y:g} 有 {len(lo.edges)} 条柱边，"
                f"y={hi.y:g} 有 {len(hi.edges)} 条，第 {short} 对起缺失"))
            return ValidationResult(False, defects)

        # 3) 交叉：截段内两根柱边直线相交或共线重叠。
        lines = [interp_line((lo.edges[i], lo.y), (hi.edges[i], hi.y),
                             "edge", lens=i)
                 for i in range(len(lo.edges))]
        cross = _first_crossing(lines, lo.y, hi.y)
        if cross is not None:
            i, j, detail = cross
            defects.append(Defect(
                "crossing", band, i,
                f"柱边 {i} 与柱边 {j} 在截段 y∈[{lo.y:g},{hi.y:g}] {detail}"))
            return ValidationResult(False, defects)

    return ValidationResult(True)


def _first_reversed(edges: list[float]) -> int:
    # 严格数学判定：相等也是反序（零宽柱），不引入与坐标量级相关的容差。
    for i in range(1, len(edges)):
        if edges[i] <= edges[i - 1]:
            return i
    return -1


def _first_crossing(lines: list[Line], y0: float, y1: float
                    ) -> tuple[int, int, str] | None:
    for i in range(len(lines)):
        for j in range(i + 1, len(lines)):
            a, b = lines[i], lines[j]
            if abs(a.m - b.m) <= TOL:
                if abs(a.c - b.c) <= TOL:
                    return i, j, "共线重叠"
                continue
            yx = (b.c - a.c) / (a.m - b.m)
            if y0 - TOL <= yx <= y1 + TOL:
                return i, j, f"相交于 y={yx:.6g}"
    return None


def validate_workorder(order: dict) -> list[str]:
    """工单字段级校验，返回人类可读错误列表（空列表表示通过）。"""
    errs: list[str] = []
    views = order.get("views")
    if not isinstance(views, int) or not (2 <= views <= 8):
        errs.append("views 须为 2 至 8 的整数")
    sections = order.get("sections")
    if not isinstance(sections, list) or len(sections) < 2:
        errs.append("sections 至少包含两个横截面")
        return errs
    for s, sec in enumerate(sections):
        if not isinstance(sec, dict) or not isinstance(sec.get("y"), (int, float)):
            errs.append(f"截面 {s} 缺少数值型 y")
            continue
        edges = sec.get("edges")
        if not isinstance(edges, list) or not edges:
            errs.append(f"截面 {s} 缺少非空 edges 数组")
            continue
        if any(not isinstance(e, (int, float)) or not math.isfinite(e)
               for e in edges):
            errs.append(f"截面 {s} 的柱边坐标必须全为有限数值")
    frame = order.get("frame", {})
    if not isinstance(frame, dict):
        errs.append("frame 必须是对象")
    else:
        for key in ("x0", "x1", "y0", "y1"):
            if not isinstance(frame.get(key), (int, float)):
                errs.append(f"frame.{key} 必须是数值")
        if all(isinstance(frame.get(k), (int, float))
               for k in ("x0", "x1", "y0", "y1")):
            if frame["x1"] <= frame["x0"] or frame["y1"] <= frame["y0"]:
                errs.append("frame 宽高必须为正")
    pixel = order.get("pixels", {})
    if not isinstance(pixel, dict) or not isinstance(pixel.get("width"), int) \
            or not isinstance(pixel.get("height"), int) \
            or pixel["width"] <= 0 or pixel["height"] <= 0:
        errs.append("pixels.width/height 必须为正整数")
    return errs
