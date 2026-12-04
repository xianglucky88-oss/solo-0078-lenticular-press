"""验收片材与非法片材的确定性工单生成器。

验收片材（accept_valid）同时满足三个硬条件：
  1. 某根柱在中间截面柱宽突然变窄（两侧截面恢复原宽）；
  2. 存在像素被视条边与观察窗边以相反斜率切开；
  3. 存在测量截面横线从该像素内部穿过。
三类非法片材各覆盖反序、交叉、漏边对，并验证“最早缺陷 + 保留旧印样”。
"""

from __future__ import annotations

import copy
import json
import os

VIEWS = 3
# 图幅：x∈[0,100]，y∈[0,63]；标称柱宽 20，共 5 柱 6 条边。
# 高度 63 不被像素行数整除，截面 y=30、60 落在像素行内部而非边界上。
FRAME = {"x0": 0, "x1": 100, "y0": 0, "y1": 63}
# 50×30 像素：每像素 2×2.1，截面横线从像素内部穿过。
PIXELS = {"width": 50, "height": 30}


def _normal_edges(narrow: bool) -> list[float]:
    edges = [0.0, 20.0, 40.0, 60.0, 80.0, 100.0]
    if narrow:
        # 2 号柱（边 2→边 3）由 20 突然收窄到 8：右边内移，邻柱变宽，
        # 总宽守恒，边序仍严格递增。
        edges[3] = 48.0
    return edges


def accept_valid() -> dict:
    sections = [
        {"y": 0, "edges": _normal_edges(False)},
        {"y": 30, "edges": _normal_edges(True)},
        {"y": 60, "edges": _normal_edges(False)},
    ]
    # 观察窗相位（单位：视条宽）。中间截面整体向 +x 平移，而变窄柱的
    # 视条边向 -x 倾斜（m<0），于是窗边 m>0、视条边 m<0，在同一像素上
    # 形成方向相反的两次切割。
    phase = [
        [0.0, 0.0, 0.0, 0.0, 0.0],
        [0.45, 0.45, 0.6, 0.45, 0.45],
        [0.0, 0.0, 0.0, 0.0, 0.0],
    ]
    return {
        "name": "accept_valid",
        "views": VIEWS,
        "dpi": 300,
        "frame": FRAME,
        "pixels": PIXELS,
        "sections": sections,
        "window_phase": phase,
    }


def accept_reversed() -> dict:
    order = accept_valid()
    order["name"] = "accept_reversed"
    # 中间截面让边 3 退到边 2 左侧：最早反序点在 2 号柱区域。
    order["sections"][1]["edges"][3] = 35.0
    order["sections"][1]["edges"][2] = 40.0
    return order


def accept_crossing() -> dict:
    """交叉缺陷工单。

    严格递增的两组端点经线性插值在数学上不可能交叉，因此端到端可构造
    的交叉必伴随截面反序；这里用中间截面的边序反转制造截段 0 内交叉，
    校验器仍应按扫描顺序报出最早缺陷（反序优先）。纯交叉直线的检测
    能力由单元测试直接针对 _first_crossing 覆盖。
    """
    order = accept_valid()
    order["name"] = "accept_crossing"
    edges = order["sections"][1]["edges"]
    # 边1、边2 数值互换且不再递增：截面反序 + 截段内交叉同时存在。
    edges[1], edges[2] = 40.0, 20.0
    return order


def accept_missing() -> dict:
    order = accept_valid()
    order["name"] = "accept_missing"
    # 末截面少一条边，截段 1 出现漏边对。
    order["sections"][2]["edges"] = order["sections"][2]["edges"][:-1]
    return order


def accept_multi_defect() -> dict:
    """同时含两类缺陷，验证只报最早的那一个。

    截段 0 放反序（最早扫描到），截段 1 再漏边对；应只报 reversed。
    """
    order = accept_valid()
    order["name"] = "accept_multi_defect"
    edges = order["sections"][1]["edges"]
    edges[1], edges[2] = 40.0, 20.0
    order["sections"][2]["edges"] = order["sections"][2]["edges"][:-1]
    return order


def write_all(dir_path: str) -> list[str]:
    os.makedirs(dir_path, exist_ok=True)
    makers = [accept_valid, accept_reversed, accept_crossing,
              accept_missing, accept_multi_defect]
    paths = []
    for maker in makers:
        order = maker()
        path = os.path.join(dir_path, f"{order['name']}.json")
        with open(path, "w", encoding="utf-8") as fh:
            json.dump(order, fh, ensure_ascii=False, indent=2)
        paths.append(path)
    return paths
