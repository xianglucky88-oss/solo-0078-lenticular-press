#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""C v3：窄幅 high 侧漏光，只 clip 右端 W-RC L 根。"""
import copy
import os
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)
sys.path.insert(0, os.path.join(HERE, "..", "tools"))
sys.path.insert(0, os.path.join(HERE, "..", "src"))

import tune_C2 as T2  # noqa: E402
import footprint as fp  # noqa: E402


def show(cfg, tag):
    rep = fp.analyze(fp.parse_work_order(cfg))
    print(f"-- {tag}")
    for s in rep["segments"]:
        sl = s["start_limits"][0]; el = s["end_limits"][0]
        print(f"   [{s['start_mm']:.2f},{s['end_mm']:.2f}] W={s['width_mm']:.2f} {s['verdict']}")
        print(f"     L {sl['eye']}@{sl['window_id']} {sl['metric'][:4]} v={sl['actual']:.4f} leak={sl['leak']:.4f} u={sl['u_mm']:.3f}")
        print(f"     R {el['eye']}@{el['window_id']} {el['metric'][:4]} v={el['actual']:.4f} leak={el['leak']:.4f} u={el['u_mm']:.3f}")
    if not rep["segments"]:
        print("   NO SEGMENT")
    return rep


if __name__ == "__main__":
    for us, ue, lmax in [(-0.62, -0.40, 0.18), (-0.60, -0.42, 0.22),
                         (-0.58, -0.40, 0.26), (-0.65, -0.45, 0.20),
                         (-0.60, -0.38, 0.30), (-0.55, -0.42, 0.24)]:
        cfg = T2.build_C2(leak_R=("high", us, ue, lmax))
        show(cfg, f"high leak start={us} edge={ue} max={lmax}")
