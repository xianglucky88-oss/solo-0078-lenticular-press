#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""C 件（边角半柱漏光）参数搜索：找“无漏光宽段 -> 右角漏光 clip 右端”的配置。"""
import copy
import os
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, os.path.join(HERE, "..", "tools"))
sys.path.insert(0, os.path.join(HERE, "..", "src"))

import make_fixtures as mf  # noqa: E402
import footprint as fp     # noqa: E402


def build_C_cfg(X=200.0, sL0=-10.0, eps=6.0, tmin=0.60, cmax=0.20,
                leak_R=None, leak_L=None, xf=None):
    cfg = mf.wo_base("WO-C", "C", eps, tmin, cmax)
    pl, pr = mf.crossfade_curves(xf or mf.XF_STEEP, peak=0.98, d=1.0, u_l=0.0, u_r=-1.0)
    kappa = mf.D / X
    xs = [(-230, "left", "W-LC", True), (-90, "left", "W-L1", False),
          (90, "right", "W-R1", False), (230, "right", "W-RC", True)]
    for x, side, wid, corner in xs:
        c = -kappa * mf.angle_L(sL0, x)
        nodes = mf.calib_table_line(kappa, c, kink_theta=26.0, outer_slope=0.6)
        leak = None
        if wid == "W-RC" and leak_R:
            leak = {"side": leak_R[0], "u_start": leak_R[1], "u_edge": leak_R[2],
                    "max_transmission": leak_R[3]}
        if wid == "W-LC" and leak_L:
            leak = {"side": leak_L[0], "u_start": leak_L[1], "u_edge": leak_L[2],
                    "max_transmission": leak_L[3]}
        cfg["windows"].append(mf.window(wid, side, x, nodes, pl, pr, leak=leak))
    return cfg


def analyze(cfg):
    return fp.analyze(fp.parse_work_order(cfg))


def seg_summary(rep):
    out = []
    for s in rep["segments"]:
        sl = s["start_limits"][0]
        el = s["end_limits"][0]
        out.append(dict(id=s["seg_id"], L=s["start_mm"], R=s["end_mm"], W=s["width_mm"],
                        verdict=s["verdict"],
                        Ll=f"{sl['eye']}@{sl['window_id']}/{sl['metric'][:4]}/leak{sl['leak']:.3f}/v{sl['actual']:.3f}",
                        Rl=f"{el['eye']}@{el['window_id']}/{el['metric'][:4]}/leak{el['leak']:.3f}/v{el['actual']:.3f}"))
    return out


def no_leak(cfg):
    c2 = copy.deepcopy(cfg)
    for w in c2["windows"]:
        w.pop("edge_leak", None)
    return c2


if __name__ == "__main__":
    # 手工候选：右角 W-RC 在 R 眼干净带 u≈-0.7..-1.3 加 low 侧漏光
    candidates = []
    for X in (180.0, 220.0, 260.0):
        for cmax in (0.18, 0.22, 0.26):
            for lmax in (0.30, 0.40, 0.50):
                leak_R = ("low", -0.65, -1.35, lmax)
                cfg = build_C_cfg(X=X, cmax=cmax, leak_R=leak_R,
                                  leak_L=("high", 0.9, 1.7, 0.25))
                rep_l = analyze(cfg)
                rep_0 = analyze(no_leak(cfg))
                sl = seg_summary(rep_l)
                s0 = seg_summary(rep_0)
                print(f"X={X:.0f} C={cmax} lmax={lmax}")
                print("  leak :", sl)
                print("  noleak:", s0)
