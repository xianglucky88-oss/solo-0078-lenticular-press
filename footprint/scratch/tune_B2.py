#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""B 件sharp-hat 参数搜索（设计期）。目标：单段 W≈9..16，peakM 很小，eps=8 下 pending。"""
import os
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, os.path.join(HERE, "..", "tools"))
sys.path.insert(0, os.path.join(HERE, "..", "src"))

import make_fixtures as mf  # noqa: E402
import footprint as fp     # noqa: E402


def sharp_curves(hw=0.10, peak=1.0):
    """L 峰 u=0、R 峰 u=-1 的窄尖峰；hw 为半高-ish 拐点 u 距离。"""
    pl = [
        [-1.0, 0.0], [-0.5, 0.0], [-hw * 2.2, 0.02], [-hw * 1.4, 0.30],
        [-hw, 0.62], [-hw * 0.5, 0.90], [0.0, peak],
        [hw * 0.5, 0.90], [hw, 0.62], [hw * 1.4, 0.30],
        [hw * 2.2, 0.02], [0.5, 0.0], [1.0, 0.0],
    ]
    # R = L 平移 -1：R(u) = L(u+1)
    pr = []
    for u in [round(-2.0 + i * 0.05, 3) for i in range(81)]:
        t = fp.piecewise_linear(pl, u + 1.0)
        pr.append([u, round(0.0 if t is None else t, 5)])
    pr = sorted(pr)
    return sorted(pl), pr


def build_B2(hw, delta, tmin, cmax, eps, kscale=1.0, xs=None):
    cfg = mf.wo_base("WO-B2", "B2", eps, tmin, cmax)
    pl, pr = sharp_curves(hw)
    kappa = kscale * mf.D / mf.IPD
    if xs is None:
        xs = [(-120, "left", "W-L1"), (-40, "left", "W-L2"),
              (40, "right", "W-R1"), (120, "right", "W-R2")]
    for x, side, wid in xs:
        cw = -kappa * mf.angle_L(0.0, x) + delta
        nodes = mf.calib_table_line(kappa, cw, kink_theta=30.0, outer_slope=0.8)
        cfg["windows"].append(mf.window(wid, side, x, nodes, pl, pr))
    return cfg


def compact(cfg):
    wo = fp.parse_work_order(cfg)
    rep = fp.analyze(wo)
    eb = rep["eye_best"]
    out = [f"sep={eb['separation_mm']:.2f} n={len(rep['segments'])}"]
    for s in rep["segments"]:
        sl = s["start_limits"][0]
        el = s["end_limits"][0]
        out.append(
            f"[{s['start_mm']:.2f},{s['end_mm']:.2f}]W{s['width_mm']:.2f}/{s['verdict']} "
            f"peakM={s['peak_margin']:+.5f} "
            f"L:{sl['eye']}@{sl['window_id']}:{sl['metric'][:4]} v={sl['actual']:.4f} m={sl['margin']:+.4f} "
            f"R:{el['eye']}@{el['window_id']}:{el['metric'][:4]} v={el['actual']:.4f} m={el['margin']:+.4f}")
    return " || ".join(out)


if __name__ == "__main__":
    for hw in (0.06, 0.09, 0.12):
        for delta in (0.02, 0.06, 0.10):
            for tmin in (0.80, 0.88, 0.94):
                for kscale in (0.9, 1.0, 1.1):
                    cfg = build_B2(hw, delta, tmin, 0.05, 8.0, kscale)
                    line = compact(cfg)
                    # 只打印有段且宽度在 6..20 的
                    if "n=1" in line:
                        import re
                        m = re.search(r"W([0-9.]+)/(pending|firm)", line)
                        if m and 6 <= float(m.group(1)) <= 20:
                            print(f"hw={hw} d={delta} T={tmin} k={kscale} :: {line}")
