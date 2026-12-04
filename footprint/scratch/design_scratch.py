#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""设计期探索脚本（不参与交付验证）：参数试算与网格搜索。"""
import copy
import math
import os
import sys

sys.path.insert(0, os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "src"))
import footprint as fp  # noqa: E402


def prof_wide():
    """干净的双源周期响应 P=2：L 峰在相位 0，R 峰在相位 ±1。
    宽净槽 + 可控交叉衰减。返回 (PL, PR) 点列（已排序）。"""
    PL = [
        [-1.00, 0.00], [-0.92, 0.02], [-0.85, 0.10], [-0.78, 0.35],
        [-0.72, 0.62], [-0.66, 0.82], [-0.55, 0.93], [-0.30, 0.97],
        [0.00, 0.98],
        [0.30, 0.97], [0.55, 0.93], [0.66, 0.82], [0.72, 0.62],
        [0.78, 0.35], [0.85, 0.10], [0.92, 0.02], [1.00, 0.00],
    ]
    # R = L 平移一个槽位：R(u) = L(wrap(u+1))
    import math as _m
    def wrap(u, P=2.0):
        h = P / 2
        return ((u + h) % P) - h
    PR = []
    for u in [i / 20 for i in range(-20, 21)]:
        uL = wrap(u + 1.0)
        t = fp.piecewise_linear(PL, uL)
        PR.append([round(u, 4), round(t, 5)])
    PR = sorted(PR)
    return PL, PR


def prof_narrow(margin=0.5):
    """窄槽、陡峭交叉（用于 B 件勉强通过）：峰高 0.99，
    T_min 取 0.90 时半宽很小；交叉串入快速上升。"""
    PL = [
        [-1.00, 0.00], [-0.80, 0.00], [-0.62, 0.02], [-0.52, 0.10],
        [-0.46, 0.35], [-0.40, 0.75], [-0.30, 0.96], [-0.15, 0.99],
        [0.00, 0.995],
        [0.15, 0.99], [0.30, 0.96], [0.40, 0.75], [0.46, 0.35],
        [0.52, 0.10], [0.62, 0.02], [0.80, 0.00], [1.00, 0.00],
    ]
    def wrap(u, P=2.0):
        h = P / 2
        return ((u + h) % P) - h
    PR = []
    for u in [i / 20 for i in range(-20, 21)]:
        uL = wrap(u + 1.0)
        t = fp.piecewise_linear(PL, uL)
        PR.append([round(u, 4), round(t, 5)])
    PR = sorted(PR)
    return PL, PR


def calib_line(kappa, c, kink=None):
    """u = kappa*theta_rad + c，节点每 10 度；可选折点 (theta_deg, u)。"""
    nodes = []
    for th in (-40, -30, -20, -10, 0, 10, 20, 30, 40):
        u = kappa * math.radians(th) + c
        nodes.append({"theta_deg": float(th), "u_mm": round(u, 5)})
    if kink:
        kth, ku = kink
        # 在 kth 处插入折点并把其后节点重映射到折线段（保持两段线性）
        nodes = [n for n in nodes if n["theta_deg"] != kth]
        nodes.append({"theta_deg": float(kth), "u_mm": round(ku, 5)})
        nodes.sort(key=lambda n: n["theta_deg"])
        # 折点两侧用两条直线：重新生成左右节点
        left = [n for n in nodes if n["theta_deg"] <= kth]
        right = [n for n in nodes if n["theta_deg"] >= kth]
        th0_l, u0_l = left[0]["theta_deg"], left[0]["u_mm"]
        kl = (ku - u0_l) / math.radians(kth - th0_l) if kth != th0_l else kappa
        out_l = []
        for th in (-40, -30, -20, -10, 0):
            if th <= kth:
                out_l.append({"theta_deg": float(th),
                              "u_mm": round(u0_l + kl * math.radians(th - th0_l), 5)})
        th1_r, u1_r = right[-1]["theta_deg"], right[-1]["u_mm"]
        kr = (u1_r - ku) / math.radians(th1_r - kth) if th1_r != kth else kappa
        out_r = []
        for th in (kth, 10, 20, 30, 40):
            if th >= kth:
                out_r.append({"theta_deg": float(th),
                              "u_mm": round(ku + kr * math.radians(th - kth), 5)})
        nodes = out_l + [n for n in out_r if n["theta_deg"] != kth]
    return nodes


def make_cfg(wo_id="SCRATCH", D=700.0, ipd=64.0, seg=(-300, 300), eps=6.0,
             tmin=0.6, cmax=0.18, xs=(-200, -80, 80, 200),
             kappa=3.6, c=0.0, profiles=None, leaks=None, kink=None,
             per_window_c=None):
    pl, pr = profiles or prof_hats()
    cfg = {
        "work_order_id": wo_id, "title": "scratch",
        "viewing_distance_mm": D, "eye_spacing_mm": ipd,
        "standing_segment_mm": list(seg), "endpoint_error_mm": eps,
        "limits": {"min_transmittance": tmin, "max_crosstalk": cmax},
        "sources": [{"id": "SRC_L", "name": "L"}, {"id": "SRC_R", "name": "R"}],
        "eye_sources": {"L": "SRC_L", "R": "SRC_R"},
        "windows": [],
    }
    sides = {x: ("left" if x < 0 else "right") for x in xs}
    for i, x in enumerate(xs):
        cc = per_window_c[i] if per_window_c else c
        w = {
            "window_id": f"W{i+1}", "side": sides[x], "x_mm": float(x),
            "calibration": {"nodes": calib_line(kappa, cc, kink)},
            "optics": {"period_mm": 2.0,
                       "profiles": {"SRC_L": pl, "SRC_R": pr}},
            "eye_sources": {"L": "SRC_L", "R": "SRC_R"},
        }
        if leaks and leaks[i]:
            w["edge_leak"] = leaks[i]
        cfg["windows"].append(w)
    return cfg


def summary(cfg, label=""):
    wo = fp.parse_work_order(cfg)
    rep = fp.analyze(wo)
    eb = rep["eye_best"]
    print(f"-- {label}: eyeL={eb['L']['s_mm']:.1f}(T={eb['L'].get('worst_target_T', eb['L'].get('worst_margin')):.3f}) "
          f"eyeR={eb['R']['s_mm']:.1f}(T={eb['R'].get('worst_target_T', eb['R'].get('worst_margin')):.3f}) sep={eb['separation_mm']:.1f} "
          f"nseg={len(rep['segments'])}")
    for seg in rep["segments"]:
        sl = seg["start_limits"][0] if seg["start_limits"] else None
        el = seg["end_limits"][0] if seg["end_limits"] else None
        def fmt(li):
            if not li:
                return "-"
            return (f"{li['eye']}/{li['window_id']}/{li['metric'][:4]}"
                    f" v={li['actual']:.3f} m={li['margin']:+.3f}")
        print(f"   {seg['seg_id']} [{seg['start_mm']:7.2f},{seg['end_mm']:7.2f}] "
              f"W={seg['width_mm']:6.1f} {seg['verdict']:7s} peakM={seg['peak_margin']:+.4f}")
        print(f"        Lend {seg['start_kind']:9s} {fmt(sl)}")
        print(f"        Rend {seg['end_kind']:9s} {fmt(el)}")
    return rep


if __name__ == "__main__":
    mode = sys.argv[1] if len(sys.argv) > 1 else "Agrid"
    if mode == "Agrid":
        # 共享标定 + 聚拢窗位，搜索 kappa / 阈值 / 谱宽
        xs = (-70, -25, 25, 70)
        for kappa in (4.5, 6.0, 8.0, 10.0):
            for tmin, cmax in ((0.55, 0.22), (0.5, 0.28), (0.45, 0.32)):
                for hw in (0.55, 0.7):
                    pl, pr = prof_hats(half_w=hw)
                    cfg = make_cfg(xs=xs, kappa=kappa, c=0.0, tmin=tmin,
                                   cmax=cmax, eps=6.0, profiles=(pl, pr))
                    rep = summary(cfg, f"A xs={xs} k={kappa} T>{tmin} C<{cmax} hw={hw}")
    elif mode == "Agrid2":
        xs = (-200, -80, 80, 200)
        D, b = 700.0, 64.0
        pl, pr = prof_wide()
        for a in (120.0, 160.0, 200.0, 240.0):
            for tmin, cmax, eps in ((0.35, 0.45, 6.0), (0.30, 0.55, 6.0),
                                    (0.40, 0.50, 8.0), (0.25, 0.60, 5.0)):
                cfg = make_cfg(wo_id="WO-A", xs=xs, tmin=tmin, cmax=cmax, eps=eps,
                               profiles=(pl, pr))
                cfg["windows"] = []
                for i, x in enumerate(xs):
                    thL = math.atan2(x - a + b / 2, D)
                    thR = math.atan2(x + a - b / 2, D)
                    kappa = 1.0 / (thR - thL)
                    c = -kappa * thL
                    thetas = [-40, -30, -20, -10, 0, 10, 20, 30, 40]
                    nodes = []
                    for th in thetas:
                        if abs(th) <= 30:
                            u = kappa * math.radians(th) + c
                        elif th > 30:
                            u30 = kappa * math.radians(30) + c
                            u = u30 + 0.55 * kappa * math.radians(th - 30)
                        else:
                            um30 = kappa * math.radians(-30) + c
                            u = um30 + 0.55 * kappa * math.radians(th + 30)
                        nodes.append({"theta_deg": float(th), "u_mm": round(u, 5)})
                    cfg["windows"].append({
                        "window_id": f"W-L{i+1}" if x < 0 else f"W-R{i+1}",
                        "side": "left" if x < 0 else "right", "x_mm": float(x),
                        "calibration": {"nodes": nodes},
                        "optics": {"period_mm": 2.0,
                                   "profiles": {"SRC_L": pl, "SRC_R": pr}},
                        "eye_sources": {"L": "SRC_L", "R": "SRC_R"}})
                summary(cfg, f"GRID a={a:.0f} T={tmin} C={cmax} eps={eps}")

    elif mode in ("Afit", "A2"):
        # 按期望眼最佳中心 sL=+a / sR=-a 反推每窗标定直线，外侧加折点。
        a = float(sys.argv[2]) if len(sys.argv) > 2 else 200.0
        sL, sR = a, -a
        xs = (-200, -80, 80, 200)
        D, b = 700.0, 64.0
        pl, pr = prof_wide()
        tmin = float(sys.argv[3]) if len(sys.argv) > 3 else 0.45
        cmax = float(sys.argv[4]) if len(sys.argv) > 4 else 0.28
        eps = float(sys.argv[5]) if len(sys.argv) > 5 else 6.0
        cfg = make_cfg(wo_id="WO-A", xs=xs, tmin=tmin, cmax=cmax, eps=eps,
                       profiles=(pl, pr))
        cfg["windows"] = []
        for i, x in enumerate(xs):
            thL = math.atan2(x - sL + b / 2, D)      # L 眼在 sL 对该窗角
            thR = math.atan2(x - sR - b / 2, D)      # R 眼在 sR 对该窗角
            kappa = 1.0 / (thR - thL)                # u_R(=1) - u_L(=0)
            c = -kappa * thL
            print(f"x={x:5.0f} thL={math.degrees(thL):7.2f} thR={math.degrees(thR):7.2f} "
                  f"kappa={kappa:6.3f} c={c:7.3f}")
            thetas = [-40, -30, -20, -10, 0, 10, 20, 30, 40]
            nodes = []
            for th in thetas:
                if abs(th) <= 30:
                    u = kappa * math.radians(th) + c
                elif th > 30:
                    u30 = kappa * math.radians(30) + c
                    u = u30 + 0.55 * kappa * math.radians(th - 30)
                else:
                    um30 = kappa * math.radians(-30) + c
                    u = um30 + 0.55 * kappa * math.radians(th + 30)
                nodes.append({"theta_deg": float(th), "u_mm": round(u, 5)})
            w = {
                "window_id": f"W-L{i+1}" if x < 0 else f"W-R{i+1}",
                "side": "left" if x < 0 else "right",
                "x_mm": float(x),
                "calibration": {"nodes": nodes},
                "optics": {"period_mm": 2.0,
                           "profiles": {"SRC_L": pl, "SRC_R": pr}},
                "eye_sources": {"L": "SRC_L", "R": "SRC_R"},
            }
            cfg["windows"].append(w)
        summary(cfg, f"A2 a={a} T={tmin} C={cmax} eps={eps}")
