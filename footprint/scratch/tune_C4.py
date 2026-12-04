#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""C v4：评分搜索——右端唯一由 W-RC 漏光限制，左端不受漏光影响，反事实成立。"""
import copy
import os
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)
sys.path.insert(0, os.path.join(HERE, "..", "tools"))
sys.path.insert(0, os.path.join(HERE, "..", "src"))

import tune_C2 as T2  # noqa: E402
import footprint as fp  # noqa: E402


def evalc(cfg):
    return fp.analyze(fp.parse_work_order(cfg))


def no_leak(cfg):
    c2 = copy.deepcopy(cfg)
    for w in c2["windows"]:
        w.pop("edge_leak", None)
    return c2


def score(rep, rep0):
    if len(rep["segments"]) != 1:
        return None
    s = rep["segments"][0]
    sl, el = s["start_limits"][0], s["end_limits"][0]
    s0 = rep0["segments"][0] if rep0["segments"] else None
    if s["verdict"] != "firm" or s["width_mm"] < 15:
        return None
    # 期望：右端 = L 眼 @ W-RC 串入且漏光显著；左端漏光很小
    if not (el["window_id"] == "W-RC" and el["eye"] == "L" and el["metric"] == "crosstalk"
            and el["leak"] > 0.05):
        return None
    if sl["leak"] > 0.03:
        return None
    if s0 is None or s0["end_mm"] - s["end_mm"] < 8.0:
        return None
    return dict(L=s["start_mm"], R=s["end_mm"], W=s["width_mm"],
                Ll=f"{sl['eye']}@{sl['window_id']} leak{sl['leak']:.3f} v{sl['actual']:.3f}",
                Rl=f"{el['eye']}@{el['window_id']} leak{el['leak']:.3f} v{el['actual']:.3f} u{el['u_mm']:.3f}",
                noleak_R=s0["end_mm"], noleak_L=s0["start_mm"],
                clip=s0["end_mm"] - s["end_mm"])


if __name__ == "__main__":
    hits = []
    for cmax in (0.16, 0.20, 0.24):
        base = T2.build_C2(cmax=cmax)
        rep0 = evalc(no_leak(base))
        for us in (-0.30, -0.40, -0.50, -0.60, -0.70):
            for ue in (-0.20, -0.30, -0.40, -0.50):
                if ue <= us:
                    continue
                for lmax in (0.10, 0.16, 0.22, 0.30, 0.40, 0.55):
                    cfg = T2.build_C2(cmax=cmax,
                                      leak_R=("high", float(us), float(ue), lmax))
                    rep = evalc(cfg)
                    sc = score(rep, rep0)
                    if sc:
                        hits.append((cmax, us, ue, lmax, sc))
    print(f"hits={len(hits)}")
    for h in hits[:40]:
        print(h)
