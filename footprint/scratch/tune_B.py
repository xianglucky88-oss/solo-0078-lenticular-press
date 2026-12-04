#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""B 件参数网格调参（设计期）。"""
import os
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, os.path.join(HERE, "..", "tools"))
sys.path.insert(0, os.path.join(HERE, "..", "src"))

import make_fixtures as mf  # noqa: E402
import footprint as fp     # noqa: E402


def build_B_param(delta_u, tmin, cmax, eps, kscale=1.0):
    # 复制 build_B 逻辑但可调 kappa 倍率
    import math
    cfg = mf.wo_base("WO-B", "B", eps, tmin, cmax)
    pl, pr = mf.crossfade_curves(mf.XF_NARROW, peak=0.995, d=1.0, u_l=0.0, u_r=-1.0)
    kappa = kscale * mf.D / mf.IPD
    xs = [(-120, "left", "W-L1"), (-40, "left", "W-L2"),
          (40, "right", "W-R1"), (120, "right", "W-R2")]
    for x, side, wid in xs:
        cw = -kappa * mf.angle_L(0.0, x) + delta_u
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
            f"peakM={s['peak_margin']:+.5f} cert={s['certified_start_mm']},{s['certified_end_mm']} "
            f"L:{sl['eye']}@{sl['window_id']}:{sl['metric'][:4]} v={sl['actual']:.4f} m={sl['margin']:+.4f} "
            f"R:{el['eye']}@{el['window_id']}:{el['metric'][:4]} v={el['actual']:.4f} m={el['margin']:+.4f}")
    return " || ".join(out)


if __name__ == "__main__":
    for delta in (0.10, 0.16, 0.22, 0.30):
        for tmin in (0.95, 0.97, 0.985):
            for cmax in (0.08, 0.12):
                for eps in (8.0, 10.0):
                    cfg = build_B_param(delta, tmin, cmax, eps)
                    print(f"d={delta:.2f} T={tmin} C={cmax} eps={eps} :: {compact(cfg)}")
