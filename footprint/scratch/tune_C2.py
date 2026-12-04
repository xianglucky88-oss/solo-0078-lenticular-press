#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""C 件 v2：匹配标定 + 把 W-RC 半柱漏光对准右端边界分支，搜索 clip 效果。"""
import copy
import os
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, os.path.join(HERE, "..", "tools"))
sys.path.insert(0, os.path.join(HERE, "..", "src"))

import make_fixtures as mf  # noqa: E402
import footprint as fp     # noqa: E402


def build_C2(cmax=0.16, tmin=0.62, eps=6.0, xf=None, peak=0.98,
             leak_R=None, leak_L=None, xs=None, kink=26.0):
    cfg = mf.wo_base("WO-C", "C", eps, tmin, cmax)
    pl, pr = mf.crossfade_curves(xf or mf.XF_STEEP, peak=peak, d=1.0, u_l=0.0, u_r=-1.0)
    if xs is None:
        xs = [(-230, "left", "W-LC", True), (-90, "left", "W-L1", False),
              (90, "right", "W-R1", False), (230, "right", "W-RC", True)]
    for x, side, wid, corner in xs:
        # 匹配标定：s=0 处 L 眼->u=0、R 眼->u=-1（IPD 角差恰好映射一个槽距）
        thL0 = mf.angle_L(0.0, x)
        thR0 = mf.angle_R(0.0, x)
        kappa = 1.0 / (thL0 - thR0)
        c = -kappa * thL0
        nodes = mf.calib_table_line(kappa, c, kink_theta=kink, outer_slope=0.6)
        leak = None
        if wid == "W-RC" and leak_R:
            leak = {"side": leak_R[0], "u_start": leak_R[1], "u_edge": leak_R[2],
                    "max_transmission": leak_R[3]}
        if wid == "W-LC" and leak_L:
            leak = {"side": leak_L[0], "u_start": leak_L[1], "u_edge": leak_L[2],
                    "max_transmission": leak_L[3]}
        cfg["windows"].append(mf.window(wid, side, x, nodes, pl, pr, leak=leak))
    return cfg


def no_leak(cfg):
    c2 = copy.deepcopy(cfg)
    for w in c2["windows"]:
        w.pop("edge_leak", None)
    return c2


def show(tag, cfg):
    rep = fp.analyze(fp.parse_work_order(cfg))
    print(f"-- {tag}")
    for s in rep["segments"]:
        sl = s["start_limits"][0]; el = s["end_limits"][0]
        print(f"   [{s['start_mm']:.2f},{s['end_mm']:.2f}] W={s['width_mm']:.2f} {s['verdict']} "
              f"peakM={s['peak_margin']:+.4f}")
        print(f"     Lend {sl['eye']}@{sl['window_id']} {sl['metric']} v={sl['actual']:.4f} "
              f"thr={sl['threshold']} leak={sl['leak']:.4f} u={sl['u_mm']:.3f} theta={sl['theta_deg']:.2f}")
        print(f"     Rend {el['eye']}@{el['window_id']} {el['metric']} v={el['actual']:.4f} "
              f"thr={el['threshold']} leak={el['leak']:.4f} u={el['u_mm']:.3f} theta={el['theta_deg']:.2f}")
    return rep


if __name__ == "__main__":
    # 先看无漏光基线
    base = build_C2()
    show("C2 no-leak baseline", no_leak(base))
    # 右角漏光：low 侧，在 L 眼右移穿越的 u≈-0.1..-0.6 区间爬升
    for us, ue, lmax in [(-0.05, -0.60, 0.30), (-0.10, -0.70, 0.35),
                         (-0.0, -0.55, 0.25), (-0.15, -0.80, 0.45)]:
        cfg = build_C2(leak_R=("low", us, ue, lmax))
        show(f"C2 leak_R low [{us},{ue}] max={lmax}", cfg)
