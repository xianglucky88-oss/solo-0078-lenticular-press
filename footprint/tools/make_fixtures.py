#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""
生成三个确定性核对件（工单 JSON）并写入 data/。

三个件对应任务要求的三种核对现象：
  WO-A far_optima      —— 左右眼各自最佳处隔得很远，但存在共同通过段，
                          段两端由不同眼 / 小窗限制；eps 下为可签段。
  WO-B barely_pass     —— 两眼在一段内都勉强通过（峰值余量极小、段很窄），
                          段宽 <= 2*端点误差，按规则整段报待查。
  WO-C corner_leak      —— 左右外角小窗为半柱切割边，半柱漏光使一侧站位
                          串入超限、该端不能签；关掉漏光反事实下该处合格。

生成器只使用标准库；probe 子命令调用 ../src/footprint.py 试算以便定参。
"""
import json
import math
import os
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
DATA_DIR = os.path.abspath(os.path.join(HERE, "..", "data"))
SRC_DIR = os.path.abspath(os.path.join(HERE, "..", "src"))
sys.path.insert(0, SRC_DIR)

import footprint as fp  # noqa: E402

D = 700.0
IPD = 64.0
SEG = [-300.0, 300.0]


# ---------------------------------------------------------------------------
# 响应曲线工具
# ---------------------------------------------------------------------------

def crossfade_curves(x_pts, peak=0.98, d=1.0, u_l=0.0, u_r=-1.0):
    """以归一化相位 x=r/d（从 L 峰朝向 R 槽）定义对称交叉衰减 f(x)，
    返回非周期的 SRC_L / SRC_R 绝对透过点列（物理 u 坐标）。

    L 峰在 u_l，R 峰在 u_r（|u_l-u_r|=d）。两条曲线互为镜像交叉。
    """
    f = [(x, peak * v) for x, v in x_pts]  # v 为相对峰高
    # L 曲线：u = u_l + x*d（朝 R 方向，这里 u_r = u_l - d，故另一侧）
    # 约定 u_r = u_l - d（R 在 -u 侧），L 朝 R 的位移是 u 减小。
    pl = []
    for x, t in f:
        pl.append([round(u_l - x * d, 5), round(t, 5)])
    # L 在背离 R 的另一侧（u 增大方向）给同样的窄 flank 到 0
    back = [(0.30, 0.99), (0.45, 0.90), (0.55, 0.70), (0.62, 0.45),
            (0.70, 0.22), (0.80, 0.06), (0.90, 0.01), (1.0, 0.0)]
    for x, v in back:
        pl.append([round(u_l + x * d, 5), round(peak * v, 5)])
    pl = sorted(pl)
    # R 曲线：峰在 u_r=u_l-d；朝 L 方向（u 增大）的交叉侧翼用 f(1-x) 镜像
    pr = []
    for x, t in f:  # x 是距 R 峰朝 L 的归一化距离
        pr.append([round(u_r + x * d, 5), round(t, 5)])
    for x, v in back:  # R 背离 L 的另一侧（u 更小）
        pr.append([round(u_r - x * d, 5), round(peak * v, 5)])
    pr = sorted(pr)
    return pl, pr


# 陡峭交叉：C_max≈0.22 时交叉点 x≈0.46；T_min=0.6 时 x≈0.48
XF_STEEP = [
    (0.00, 1.00), (0.20, 0.995), (0.35, 0.98), (0.42, 0.93),
    (0.46, 0.82), (0.49, 0.62), (0.52, 0.38), (0.56, 0.18),
    (0.62, 0.05), (0.72, 0.01), (1.00, 0.0),
]

# 更窄更陡（B 件）：高透平台到 x≈0.3，随后快速跌落
XF_NARROW = [
    (0.00, 1.00), (0.18, 0.999), (0.28, 0.99), (0.34, 0.95),
    (0.38, 0.80), (0.41, 0.55), (0.44, 0.25), (0.48, 0.08),
    (0.55, 0.01), (1.00, 0.0),
]


def calib_table_line(kappa, c, kink_theta=28.0, outer_slope=0.55,
                     thetas=(-40, -32, -24, -12, 0, 12, 24, 32, 40)):
    """中心段（|theta|<=kink_theta）为设计直线 u=kappa*theta_rad+c；
    外侧折点用 outer_slope*kappa，形成真正的分段线性标定。"""
    nodes = []
    for th in thetas:
        if abs(th) <= kink_theta:
            u = kappa * math.radians(th) + c
        elif th > kink_theta:
            uk = kappa * math.radians(kink_theta) + c
            u = uk + outer_slope * kappa * math.radians(th - kink_theta)
        else:
            uk = kappa * math.radians(-kink_theta) + c
            u = uk + outer_slope * kappa * math.radians(th + kink_theta)
        nodes.append({"theta_deg": float(th), "u_mm": round(u, 5)})
    return nodes


def angle_L(s, x):
    return math.atan2(x - (s - IPD / 2), D)


def angle_R(s, x):
    return math.atan2(x - (s + IPD / 2), D)


def window(wid, side, x, nodes, pl, pr, leak=None, period=None):
    w = {
        "window_id": wid,
        "side": side,
        "x_mm": float(x),
        "calibration": {"nodes": nodes},
        "optics": {"profiles": {"SRC_L": pl, "SRC_R": pr}},
        "eye_sources": {"L": "SRC_L", "R": "SRC_R"},
    }
    if period is not None:
        w["optics"]["period_mm"] = period
    if leak is not None:
        w["edge_leak"] = leak
    return w


def wo_base(wo_id, title, eps, tmin, cmax):
    return {
        "work_order_id": wo_id,
        "title": title,
        "viewing_distance_mm": D,
        "eye_spacing_mm": IPD,
        "standing_segment_mm": list(SEG),
        "endpoint_error_mm": eps,
        "limits": {"min_transmittance": tmin, "max_crosstalk": cmax},
        "sources": [
            {"id": "SRC_L", "name": "左眼应看源图（立体左视图）"},
            {"id": "SRC_R", "name": "右眼应看源图（立体右视图）"},
        ],
        "eye_sources": {"L": "SRC_L", "R": "SRC_R"},
        "windows": [],
    }


# ---------------------------------------------------------------------------
# 件 A：远最佳
# ---------------------------------------------------------------------------

def build_A(X=240.0, sL0=-40.0, eps=6.0, tmin=0.60, cmax=0.30,
            xf=None, xs=None, kink=28.0, outer=0.55):
    cfg = wo_base("WO-A-FAR-BEST", "核对件A：左右眼最佳处远离", eps, tmin, cmax)
    pl, pr = crossfade_curves(xf or XF_STEEP, peak=0.98, d=1.0, u_l=0.0, u_r=-1.0)
    # 自然失配参数：X = D*d/kappa（槽角间距对应的站位尺度），
    # 则 L 最佳簇在 sL0，R 最佳簇约在 sL0 + (X - IPD)。
    kappa = D * 1.0 / X
    if xs is None:
        xs = [(-190, "left", "W-L1"), (-70, "left", "W-L2"),
              (70, "right", "W-R1"), (190, "right", "W-R2")]
    for x, side, wid in xs:
        # 令该窗 L 眼在 sL0 正对 L 槽 u=0：c = -kappa*theta_L(sL0,x)
        c = -kappa * angle_L(sL0, x)
        nodes = calib_table_line(kappa, c, kink_theta=kink, outer_slope=outer)
        cfg["windows"].append(window(wid, side, x, nodes, pl, pr))
    return cfg


def sharp_curves(hw=0.12, peak=1.0):
    """B 件专用窄尖双源响应：L 峰 u=0、R 峰 u=-1；hw 为侧翼拐点距离。"""
    pl = [
        [-1.0, 0.0], [-0.5, 0.0], [-hw * 2.2, 0.02], [-hw * 1.4, 0.30],
        [-hw, 0.62], [-hw * 0.5, 0.90], [0.0, peak],
        [hw * 0.5, 0.90], [hw, 0.62], [hw * 1.4, 0.30],
        [hw * 2.2, 0.02], [0.5, 0.0], [1.0, 0.0],
    ]
    pr = []
    for u in [round(-2.0 + i * 0.05, 3) for i in range(81)]:
        t = fp.piecewise_linear(pl, u + 1.0)
        pr.append([u, round(0.0 if t is None else t, 5)])
    return sorted(pl), sorted(pr)


# ---------------------------------------------------------------------------
# 件 B：勉强通过 -> 待查
# ---------------------------------------------------------------------------

def build_B():
    # 窄尖槽 + 近匹配标定 + 小相位偏差；共同通过段仅约 11mm，
    # 工单端点误差 eps=8mm（2eps=16 > 段宽）-> 整段判待查、不标脚印。
    eps, tmin, cmax = 8.0, 0.70, 0.15
    delta_u = 0.06
    hw = 0.12
    cfg = wo_base("WO-B-BARELY-PASS", "核对件B：两眼勉强通过（端点误差待查）",
                  eps, tmin, cmax)
    pl, pr = sharp_curves(hw=hw, peak=1.0)
    kappa = D / IPD
    xs = [(-120, "left", "W-L1"), (-40, "left", "W-L2"),
          (40, "right", "W-R1"), (120, "right", "W-R2")]
    for x, side, wid in xs:
        cw = -kappa * angle_L(0.0, x) + delta_u
        nodes = calib_table_line(kappa, cw, kink_theta=30.0, outer_slope=0.8)
        cfg["windows"].append(window(wid, side, x, nodes, pl, pr))
    return cfg


# ---------------------------------------------------------------------------
# 件 C：边角半柱漏光
# ---------------------------------------------------------------------------

def build_C():
    # 匹配标定（s=0 处左右眼分别正对 L/R 槽）给出对称宽段 [-28.2,+28.2]；
    # 右外角 W-RC 的半柱切边漏光按 high-u 分段标定爬升，只在右端分支
    # （左眼穿越 u≈-0.31）把串入顶过 C_max，右端变为 L@W-RC 漏光限制；
    # 左端分支 u<=-0.50 漏光为 0，左端限制不变。
    eps, tmin, cmax = 6.0, 0.62, 0.20
    cfg = wo_base("WO-C-CORNER-LEAK", "核对件C：边角小窗半柱漏光", eps, tmin, cmax)
    pl, pr = crossfade_curves(XF_STEEP, peak=0.98, d=1.0, u_l=0.0, u_r=-1.0)
    xs = [(-230, "left", "W-LC", True), (-90, "left", "W-L1", False),
          (90, "right", "W-R1", False), (230, "right", "W-RC", True)]
    for x, side, wid, corner in xs:
        thL0 = angle_L(0.0, x)
        thR0 = angle_R(0.0, x)
        kappa = 1.0 / (thL0 - thR0)          # IPD 角差恰好映射一个槽距 d=1
        c = -kappa * thL0
        nodes = calib_table_line(kappa, c, kink_theta=26.0, outer_slope=0.6)
        leak = None
        if wid == "W-RC":
            leak = {"side": "high", "u_start": -0.50, "u_edge": -0.40,
                    "max_transmission": 0.22}
        cfg["windows"].append(window(wid, side, x, nodes, pl, pr, leak=leak))
    return cfg


BUILDERS = {"A": build_A, "B": build_B, "C": build_C}
FILES = {"A": "wo_a_far_optima.json", "B": "wo_b_barely_pass.json",
         "C": "wo_c_corner_leak.json"}


def write_all():
    os.makedirs(DATA_DIR, exist_ok=True)
    for key, builder in BUILDERS.items():
        cfg = builder()
        path = os.path.join(DATA_DIR, FILES[key])
        with open(path, "w", encoding="utf-8") as fh:
            json.dump(cfg, fh, ensure_ascii=False, indent=2)
        print("wrote", path)


def probe(key):
    cfg = BUILDERS[key]()
    wo = fp.parse_work_order(cfg)
    rep = fp.analyze(wo)
    eb = rep["eye_best"]
    print(f"==== {key} {cfg['work_order_id']} ====")
    print(f"eye best L={eb['L']['s_mm']:.2f}(Tmin={eb['L']['worst_target_T']:.4f}) "
          f"R={eb['R']['s_mm']:.2f}(Tmin={eb['R']['worst_target_T']:.4f}) sep={eb['separation_mm']:.2f}")
    for seg in rep["segments"]:
        print(f" {seg['seg_id']} [{seg['start_mm']:.2f},{seg['end_mm']:.2f}] "
              f"W={seg['width_mm']:.2f} {seg['verdict']} peakM={seg['peak_margin']:+.5f} "
              f"cert=({seg['certified_start_mm']},{seg['certified_end_mm']})")
        for k in ("start", "end"):
            for li in seg[f"{k}_limits"]:
                print(f"   {k:5s} {li['eye']} {li['window_id']} {li['metric']:13s} "
                      f"v={li['actual']:.4f} thr={li['threshold']:.3f} m={li['margin']:+.4f} "
                      f"theta={li['theta_deg']:7.2f} u={li['u_mm']:7.3f} leak={li['leak']:.3f}")
    print(" roots:")
    for r in rep["roots"]:
        print(f"   s={r['s_mm']:9.3f} {r['eye']} {r['window_id']} {r['metric']:13s} "
              f"v={r['actual']:.5f} edge={r['at_calib_edge']}")


if __name__ == "__main__":
    if len(sys.argv) > 1 and sys.argv[1] == "probe":
        for k in (sys.argv[2:] or ["A", "B", "C"]):
            probe(k)
    else:
        write_all()
