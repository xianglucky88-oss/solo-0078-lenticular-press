#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""
核对脚本：用独立的稠密采样路径与独立参考算式，核对三个交付件的分析结果。

运行：python3 -I verify.py
退出码 0 = 全部核对通过；非 0 = 有失败项。
同时把中文核对结论写入 ../out/verify_report.txt。
"""
import copy
import json
import math
import os
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
DATA_DIR = os.path.abspath(os.path.join(HERE, "..", "data"))
OUT_DIR = os.path.abspath(os.path.join(HERE, "..", "out"))
sys.path.insert(0, HERE)

import footprint as fp  # noqa: E402

CHECKS: list[tuple[str, bool, str]] = []


def check(name: str, ok: bool, detail: str = "") -> None:
    CHECKS.append((name, bool(ok), detail))
    print(f"[{'PASS' if ok else 'FAIL'}] {name}" + (f" — {detail}" if detail else ""))


# ---------------------------------------------------------------------------
# 独立参考实现（不调用引擎的求值函数，只复用数据结构解析）
# ---------------------------------------------------------------------------

def ref_pl(points, x):
    """独立分段线性插值。"""
    if x < points[0][0] or x > points[-1][0]:
        return None
    for i in range(len(points) - 1):
        x0, y0 = points[i]
        x1, y1 = points[i + 1]
        if x0 <= x <= x1:
            if x1 == x0:
                return y0
            return y0 + (y1 - y0) * (x - x0) / (x1 - x0)
    return points[-1][1]


def ref_eval(wo: fp.WorkOrder, w: fp.Window, eye: str, s: float) -> dict:
    xe = s + (-0.5 if eye == "L" else 0.5) * wo.eye_spacing_mm
    theta = math.degrees(math.atan2(w.x_mm - xe, wo.distance_mm))
    u = ref_pl([(n.theta_deg, n.u_mm) for n in w.calib], theta)
    if u is None:
        return {"theta": theta, "u": None, "T": None, "C": None}
    trans = {}
    for src, curve in w.profiles.items():
        uu = u
        if w.period_mm:
            p = w.period_mm
            uu = ((u + p / 2) % p) - p / 2
        tv = ref_pl(curve, uu)
        trans[src] = 0.0 if tv is None else tv
    leak = 0.0
    if w.edge_leak is not None:
        lk = w.edge_leak
        if lk.side == "high":
            if u <= lk.u_start:
                leak = 0.0
            elif u >= lk.u_edge:
                leak = lk.max_transmission
            else:
                leak = lk.max_transmission * (u - lk.u_start) / (lk.u_edge - lk.u_start)
        else:
            if u >= lk.u_start:
                leak = 0.0
            elif u <= lk.u_edge:
                leak = lk.max_transmission
            else:
                leak = lk.max_transmission * (lk.u_start - u) / (lk.u_start - lk.u_edge)
    target = w.eye_sources[eye]
    T = trans.get(target, 0.0)
    total = sum(trans.values()) + leak
    wrong = sum(v for k, v in trans.items() if k != target) + leak
    C = wrong / (total + 1e-9) if total > 1e-12 else 0.0
    return {"theta": theta, "u": u, "T": T, "C": C, "leak": leak}


def crosscheck_math(wo: fp.WorkOrder, name: str) -> None:
    max_d = 0.0
    for w in wo.windows:
        for eye in ("L", "R"):
            for i in range(121):
                s = wo.segment_mm[0] + (wo.segment_mm[1] - wo.segment_mm[0]) * i / 120
                eng = fp.evaluate_constraint(wo, w, eye, s)
                ref = ref_eval(wo, w, eye, s)
                if eng.theta_deg is not None and ref["theta"] is not None:
                    max_d = max(max_d, abs(eng.theta_deg - ref["theta"]))
                if eng.u_mm is not None and ref["u"] is not None:
                    max_d = max(max_d, abs(eng.u_mm - ref["u"]))
                if eng.target_T is not None and ref["T"] is not None:
                    max_d = max(max_d, abs(eng.target_T - ref["T"]))
                if eng.crosstalk is not None and ref["C"] is not None:
                    max_d = max(max_d, abs(eng.crosstalk - ref["C"]))
    check(f"{name}: 独立参考算式与引擎一致", max_d < 1e-8, f"最大偏差 {max_d:.2e}")


# ---------------------------------------------------------------------------
# 稠密采样拓扑核对
# ---------------------------------------------------------------------------

def dense_runs(wo: fp.WorkOrder, step: float = 0.05):
    s0, s1 = wo.segment_mm
    n = int(math.ceil((s1 - s0) / step))
    xs = [s0 + (s1 - s0) * i / n for i in range(n + 1)]
    flags = [fp.global_pass(wo, x) for x in xs]
    runs = []
    i = 0
    while i < len(xs):
        if not flags[i]:
            i += 1
            continue
        j = i
        while j + 1 < len(xs) and flags[j + 1]:
            j += 1
        runs.append((xs[i], xs[j]))
        i = j + 1
    return xs, flags, runs


def check_topology(wo: fp.WorkOrder, rep: dict, name: str) -> None:
    xs, flags, runs = dense_runs(wo)
    segs = rep["segments"]
    # 1) 每个报告段内部稠密点必须全部合格
    inner_ok = True
    for s in segs:
        a, b = s["start_mm"], s["end_mm"]
        for x in xs:
            if a + 0.2 < x < b - 0.2 and not fp.global_pass(wo, x):
                inner_ok = False
                print(f"    段 {s['seg_id']} 内部点 {x:.2f} 被判不合格")
    check(f"{name}: 报告段内部稠密采样全部合格", inner_ok)

    # 2) 稠密合格 run 与报告段一一覆盖（端点容差 0.25mm）
    tol = 0.25
    cover_ok = len(runs) == len(segs)
    detail = f"稠密 run 数={len(runs)}，报告段数={len(segs)}"
    if cover_ok:
        for (ra, rb), s in zip(runs, segs):
            if abs(ra - s["start_mm"]) > tol or abs(rb - s["end_mm"]) > tol:
                cover_ok = False
                detail += f"；run[{ra:.2f},{rb:.2f}] vs seg[{s['start_mm']:.2f},{s['end_mm']:.2f}]"
    check(f"{name}: 稠密扫描的合格区间与报告段吻合（不连中间失败）", cover_ok, detail)

    # 3) 段间不得搭桥：若有多个段，之间间隙中点必须不合格
    gap_ok = True
    for a, b in zip(segs, segs[1:]):
        mid = 0.5 * (a["end_mm"] + b["start_mm"])
        if fp.global_pass(wo, mid):
            gap_ok = False
    check(f"{name}: 相邻段之间的失败间隙未被连接", gap_ok)


def check_endpoint_labels(wo: fp.WorkOrder, rep: dict, name: str) -> None:
    for s in rep["segments"]:
        for end_key in ("start", "end"):
            p = s[f"{end_key}_mm"]
            li = s[f"{end_key}_limits"][0]
            ev = fp.evaluate_constraint(wo, next(w for w in wo.windows if w.wid == li["window_id"]),
                                        li["eye"], p)
            if li["metric"] == "transmittance":
                actual = ev.target_T
                thr = wo.min_transmittance
                tight = (actual - thr)
            else:
                actual = ev.crosstalk
                thr = wo.max_crosstalk
                tight = (thr - actual)
            # 端点处该限制指标必须贴阈值（根精度），且它确实是全部约束中最紧的之一
            all_m = []
            for w in wo.windows:
                for eye in ("L", "R"):
                    e = fp.evaluate_constraint(wo, w, eye, p)
                    all_m.append((e.target_T - wo.min_transmittance, "T", eye, w.wid))
                    all_m.append((wo.max_crosstalk - e.crosstalk, "C", eye, w.wid))
            min_m = min(m[0] for m in all_m)
            ok = abs(tight) < 2e-3 and abs(min_m - tight) < 2e-3
            check(f"{name}: {s['seg_id']} {end_key} 限制标签正确 "
                  f"({li['eye']}@{li['window_id']}/{li['metric']})",
                  ok, f"标签余量 {tight:+.5f}，全场最小余量 {min_m:+.5f}")


# ---------------------------------------------------------------------------
# 三个件的情景核对
# ---------------------------------------------------------------------------

def main() -> int:
    os.makedirs(OUT_DIR, exist_ok=True)
    reports = {}
    for key, fname in (("A", "wo_a_far_optima.json"),
                       ("B", "wo_b_barely_pass.json"),
                       ("C", "wo_c_corner_leak.json")):
        path = os.path.join(DATA_DIR, fname)
        wo = fp.load_work_order(path)
        rep = fp.analyze(wo)
        reports[key] = (wo, rep)
        print(f"\n================ 件 {key}: {wo.title} ================")
        crosscheck_math(wo, f"件{key}")
        check_topology(wo, rep, f"件{key}")
        check_endpoint_labels(wo, rep, f"件{key}")

    # ---- 件 A：左右眼最佳处很远 + 共同可签段 + 两端不同限制眼 ----
    woA, rA = reports["A"]
    eb = rA["eye_best"]
    check("A: 左右眼各自最佳处相隔很远（≥150mm）", eb["separation_mm"] >= 150,
          f"s_L*={eb['L']['s_mm']:.1f}, s_R*={eb['R']['s_mm']:.1f}, 相隔 {eb['separation_mm']:.1f}mm")
    check("A: 恰有 1 个合格段且为 firm（ε 内缩后仍有正宽）",
          len(rA["segments"]) == 1 and rA["segments"][0]["verdict"] == "firm"
          and rA["segments"][0]["certified_width_mm"] > 10,
          str([(s["start_mm"], s["end_mm"], s["verdict"], s["certified_width_mm"]) for s in rA["segments"]]))
    sA = rA["segments"][0]
    leA, reA = sA["start_limits"][0], sA["end_limits"][0]
    check("A: 段两端由不同眼限制（左眼/右眼各管一端）", leA["eye"] != reA["eye"],
          f"左端 {leA['eye']}@{leA['window_id']}，右端 {reA['eye']}@{reA['window_id']}")
    check("A: 两端限制均为串入指标且小窗分属展品左右",
          leA["metric"] == "crosstalk" and reA["metric"] == "crosstalk"
          and {leA["window_id"], reA["window_id"]} == {"W-R2", "W-L2"},
          f"{leA['window_id']} / {reA['window_id']}")
    check("A: ε=6mm 边界待查带已列出", len(sA["pending_zones"]) == 2
          and all(z["boundary"] in ("start", "end") for z in sA["pending_zones"]))

    # ---- 件 B：两眼勉强通过的窄段，宽 <= 2ε，整段待查 ----
    woB, rB = reports["B"]
    sB = rB["segments"][0]
    check("B: 恰有 1 个窄段（5~20mm）", len(rB["segments"]) == 1 and 5 <= sB["width_mm"] <= 20,
          f"宽 {sB['width_mm']:.2f}mm")
    check("B: 段宽 <= 2×端点误差 16mm，判 pending（整段待查、不标脚印）",
          sB["verdict"] == "pending" and sB["certified_start_mm"] is None
          and sB["width_mm"] <= 2 * woB.endpoint_error_mm + 1e-9,
          f"W={sB['width_mm']:.2f}, 2ε={2*woB.endpoint_error_mm:g}")
    _, _, runsB = dense_runs(woB)
    check("B: 稠密扫描确认该窄段真实存在（不是空段/数值假象）",
          len(runsB) == 1 and runsB[0][1] - runsB[0][0] > 5,
          f"稠密 run {runsB}")
    leB, reB = sB["start_limits"][0], sB["end_limits"][0]
    check("B: 两端分别由右眼(W-R2)与左眼(W-L2)的最低透光限制（两眼都勉强）",
          leB["eye"] == "R" and leB["window_id"] == "W-R2" and leB["metric"] == "transmittance"
          and reB["eye"] == "L" and reB["window_id"] == "W-L2" and reB["metric"] == "transmittance",
          f"左端 {leB['eye']}@{leB['window_id']}/{leB['metric']} T={leB['actual']:.3f}；"
          f"右端 {reB['eye']}@{reB['window_id']}/{reB['metric']} T={reB['actual']:.3f}")
    check("B: 待查原因明确写入", any(z["boundary"] == "whole_segment" for z in sB["pending_zones"]))

    # ---- 件 C：右角半柱漏光使右端一处站位不能签（含反事实）----
    woC, rC = reports["C"]
    sC = rC["segments"][0]
    leC, reC = sC["start_limits"][0], sC["end_limits"][0]
    check("C: 恰有 1 个 firm 段", len(rC["segments"]) == 1 and sC["verdict"] == "firm",
          f"[{sC['start_mm']:.2f},{sC['end_mm']:.2f}] W={sC['width_mm']:.2f}")
    check("C: 右端由右角小窗 W-RC 的串入限制且漏光显著（半柱漏光）",
          reC["window_id"] == "W-RC" and reC["metric"] == "crosstalk" and reC["leak"] > 0.15
          and abs(reC["actual"] - woC.max_crosstalk) < 2e-3,
          f"右端 {reC['eye']}@{reC['window_id']} C={reC['actual']:.4f} 漏光={reC['leak']:.3f}")
    check("C: 左端限制不受漏光影响（leak≈0，仍为 W-RC 常规交叉串入）",
          leC["window_id"] == "W-RC" and leC["leak"] < 0.01,
          f"左端 {leC['eye']}@{leC['window_id']} leak={leC['leak']:.4f}")

    # 反事实：移除 W-RC 的 edge_leak 后重新分析
    cfgC = json.load(open(os.path.join(DATA_DIR, "wo_c_corner_leak.json"), encoding="utf-8"))
    cfg_no_leak = copy.deepcopy(cfgC)
    for w in cfg_no_leak["windows"]:
        if w["window_id"] == "W-RC":
            w.pop("edge_leak", None)
    woC0 = fp.parse_work_order(cfg_no_leak)
    rC0 = fp.analyze(woC0)
    sC0 = rC0["segments"][0]
    check("C 反事实: 去掉半柱漏光后段恢复对称且右端明显外扩",
          len(rC0["segments"]) == 1 and abs(sC0["start_mm"] + sC0["end_mm"]) < 1.0
          and sC0["end_mm"] - sC["end_mm"] > 5,
          f"无漏光 [{sC0['start_mm']:.2f},{sC0['end_mm']:.2f}]；"
          f"有漏光右端 {sC['end_mm']:.2f}；右端内收 {sC0['end_mm'] - sC['end_mm']:.2f}mm")

    # 探针站位 s*=+24：在有漏光段之外、无漏光段之内
    s_probe = 24.0
    ev_leak = [fp.evaluate_constraint(woC, w, e, s_probe)
               for w in woC.windows for e in ("L", "R")]
    ev_noleak = [fp.evaluate_constraint(woC0, w, e, s_probe)
                 for w in woC0.windows for e in ("L", "R")]
    leak_fail = [e for e in ev_leak if not e.passed(woC)]
    noleak_pass = all(e.passed(woC0) for e in ev_noleak)
    wrc_L = fp.evaluate_constraint(woC, next(w for w in woC.windows if w.wid == "W-RC"), "L", s_probe)
    check("C: 探针 s=+24mm 有漏光时不合格、且 W-RC 左眼串入（含漏光）超限",
          (not fp.global_pass(woC, s_probe)) and len(leak_fail) > 0
          and wrc_L.crosstalk > woC.max_crosstalk and wrc_L.leak > 0.1,
          f"W-RC 左眼 C={wrc_L.crosstalk:.4f} (阈值 {woC.max_crosstalk}) leak={wrc_L.leak:.3f}；"
          f"失败约束数 {len(leak_fail)}")
    check("C: 同一探针 s=+24mm 在无漏光反事实下全部眼×小窗合格", noleak_pass)

    # ---- 汇总 ----
    n_pass = sum(1 for _, ok, _ in CHECKS if ok)
    n_total = len(CHECKS)
    lines = ["柱镜脚印站位分析 —— 三件核对结果", "=" * 60]
    for name, ok, detail in CHECKS:
        lines.append(f"[{'PASS' if ok else 'FAIL'}] {name}" + (f" — {detail}" if detail else ""))
    lines.append("=" * 60)
    lines.append(f"合计 {n_pass}/{n_total} 项通过")
    report_txt = "\n".join(lines) + "\n"
    with open(os.path.join(OUT_DIR, "verify_report.txt"), "w", encoding="utf-8") as fh:
        fh.write(report_txt)
    print("\n" + report_txt)
    return 0 if n_pass == n_total else 1


if __name__ == "__main__":
    sys.exit(main())
