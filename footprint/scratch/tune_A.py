#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""A 件参数网格调参（设计期）。"""
import os
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, os.path.join(HERE, "..", "tools"))
sys.path.insert(0, os.path.join(HERE, "..", "src"))

import make_fixtures as mf  # noqa: E402
import footprint as fp     # noqa: E402


def compact(cfg):
    wo = fp.parse_work_order(cfg)
    rep = fp.analyze(wo)
    eb = rep["eye_best"]
    segs = rep["segments"]
    parts = [f"Lbest={eb['L']['s_mm']:.0f}/T{eb['L']['worst_target_T']:.2f} "
             f"Rbest={eb['R']['s_mm']:.0f}/T{eb['R']['worst_target_T']:.2f} sep={eb['separation_mm']:.0f} "
             f"n={len(segs)}"]
    for s in segs:
        sl = s["start_limits"][0]
        el = s["end_limits"][0]
        parts.append(
            f"[{s['start_mm']:.1f},{s['end_mm']:.1f}]W{s['width_mm']:.1f}/{s['verdict']} "
            f"L:{sl['eye']}@{sl['window_id']}:{sl['metric'][:4]}({sl['actual']:.2f}) "
            f"R:{el['eye']}@{el['window_id']}:{el['metric'][:4]}({el['actual']:.2f})")
    return " | ".join(parts)


if __name__ == "__main__":
    for X in (240.0, 300.0, 360.0):
        for cmax in (0.22, 0.26, 0.30):
            for tmin in (0.55, 0.60):
                for eps in (4.0, 6.0):
                    cfg = mf.build_A(X=X, sL0=-40.0, eps=eps, tmin=tmin, cmax=cmax)
                    print(f"X={X:.0f} C={cmax} T={tmin} eps={eps} :: {compact(cfg)}")
