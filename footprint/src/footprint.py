#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""
立体柱镜小样 —— 展台脚印站位分析器（标准库实现）

任务语义（见 /workspace/footprint/README.md）：
  工单给出观看距离 D、眼间距 b、允许站位线段 [s0,s1]、端点位置误差 eps，
  以及两眼各自应看的源图。展品上有若干相互分开的检验小窗（片材），
  每个小窗给出“观察角 theta -> 光窗位置 u”的分段线性标定。

  对站位坐标 s（双眼连线中点 / 脚印中心的横向坐标）：
    1. 左右眼取各自真实横向位置 x_L = s - b/2, x_R = s + b/2；
    2. 对每个小窗 w 与每只眼 e，用真实几何求观察角
       theta = atan2(x_w - x_e, D)；
    3. 用该小窗的分段线性标定 U_w(theta) 求光窗位置 u；
    4. 由片材源图槽位响应 profiles_k(u) 求各源图透过量，
       得到目标源图透光 T 与串入比 C（边角半柱漏光计入非目标透过）；
    5. 只有全部 (眼 × 小窗) 同时满足 T >= T_min 且 C <= C_max，
       该站位才合格。

  输出：互不连通的合格站位段；每段两端的限制眼/小窗/指标/实测值；
  按工单端点误差 eps 做的“合格 / 待查”边界判定。

CLI:
  python3 -I footprint.py analyze <work_order.json> [--out-json f] [--out-md f]
  python3 -I footprint.py batch <data_dir> [--outdir out]
  python3 -I footprint.py diagnose <work_order.json>
"""

from __future__ import annotations

import argparse
import json
import math
import os
import sys
from dataclasses import asdict, dataclass, field
from typing import Any, Callable

# ---------------------------------------------------------------------------
# 常量
# ---------------------------------------------------------------------------

ROOT_TOL_MM = 1e-9          # 求根位置容差 mm
ROOT_MAX_ITERS = 80
SCAN_STEP_MM = 0.20         # 阈值根扫描步长
CLUSTER_TOL_MM = 1e-5      # 同一位置多根聚类容差
EPS_METRIC = 1e-12

# 标定外 / 响应无法定义时的余量哨兵（真实余量都在 [-1, 1] 量级）
MISSING_MARGIN = -10.0


class WorkOrderError(ValueError):
    """工单数据不合法。"""


# ---------------------------------------------------------------------------
# 数据模型
# ---------------------------------------------------------------------------

@dataclass(frozen=True)
class CalibNode:
    theta_deg: float
    u_mm: float


@dataclass(frozen=True)
class EdgeLeak:
    """边角半柱漏光：沿 u 方向朝片材切边线性增强的额外非目标透过。"""
    side: str                 # "high"：u 越大越靠近切边；"low"：u 越小
    u_start: float            # 漏光开始 ramp 的位置
    u_edge: float             # 半柱切边位置（达到最大漏光）
    max_transmission: float   # 切边处漏光透过量（计入串入）


@dataclass
class Window:
    wid: str
    side: str                 # "left" / "right" / "center"
    x_mm: float               # 小窗中心在展板横向坐标系中的位置
    calib: list[CalibNode]    # 按 theta 升序的分段线性标定节点
    profiles: dict[str, list[tuple[float, float]]]  # 源图 id -> [(u, 透过量)]
    period_mm: float | None   # 源槽位周期；给出时 profiles 在一个周期内周期延拓
    edge_leak: EdgeLeak | None = None
    eye_sources: dict[str, str] = field(default_factory=dict)  # {"L": src, "R": src}


@dataclass
class WorkOrder:
    wo_id: str
    title: str
    distance_mm: float
    eye_spacing_mm: float
    segment_mm: tuple[float, float]
    endpoint_error_mm: float
    min_transmittance: float
    max_crosstalk: float
    sources: list[dict[str, str]]
    default_eye_sources: dict[str, str]
    windows: list[Window]
    raw: dict[str, Any] = field(default_factory=dict)


# ---------------------------------------------------------------------------
# 载入与校验
# ---------------------------------------------------------------------------

def _require(obj: dict, key: str, ctx: str) -> Any:
    if key not in obj:
        raise WorkOrderError(f"{ctx} 缺少字段 {key!r}")
    return obj[key]


def _num(obj: dict, key: str, ctx: str, *, positive: bool = False,
         nonneg: bool = False) -> float:
    v = _require(obj, key, ctx)
    if isinstance(v, bool) or not isinstance(v, (int, float)):
        raise WorkOrderError(f"{ctx}.{key} 必须是数字，得到 {v!r}")
    v = float(v)
    if not math.isfinite(v):
        raise WorkOrderError(f"{ctx}.{key} 必须有限")
    if positive and v <= 0:
        raise WorkOrderError(f"{ctx}.{key} 必须为正数，得到 {v}")
    if nonneg and v < 0:
        raise WorkOrderError(f"{ctx}.{key} 不能为负，得到 {v}")
    return v


def load_work_order(path: str) -> WorkOrder:
    with open(path, "r", encoding="utf-8") as fh:
        data = json.load(fh)
    return parse_work_order(data, source_path=path)


def parse_work_order(data: dict[str, Any], source_path: str = "<json>") -> WorkOrder:
    ctx = f"工单 {data.get('work_order_id', source_path)}"
    wo_id = str(data.get("work_order_id", os.path.basename(source_path)))
    title = str(data.get("title", wo_id))

    D = _num(data, "viewing_distance_mm", ctx, positive=True)
    ipd = _num(data, "eye_spacing_mm", ctx, positive=True)
    seg = _require(data, "standing_segment_mm", ctx)
    if not (isinstance(seg, list) and len(seg) == 2):
        raise WorkOrderError(f"{ctx}.standing_segment_mm 必须是 [起, 止]")
    s0, s1 = float(seg[0]), float(seg[1])
    if not (math.isfinite(s0) and math.isfinite(s1)) or s1 <= s0:
        raise WorkOrderError(f"{ctx}.standing_segment_mm 区间无效：{seg}")
    eps = _num(data, "endpoint_error_mm", ctx, nonneg=True)
    limits = _require(data, "limits", ctx)
    t_min = _num(limits, "min_transmittance", f"{ctx}.limits", nonneg=True)
    c_max = _num(limits, "max_crosstalk", f"{ctx}.limits", nonneg=True)
    if not (0.0 <= t_min <= 1.0):
        raise WorkOrderError(f"{ctx}.min_transmittance 应在 [0,1]")
    if not (0.0 <= c_max <= 1.0):
        raise WorkOrderError(f"{ctx}.max_crosstalk 应在 [0,1]")

    sources_raw = _require(data, "sources", ctx)
    if not isinstance(sources_raw, list) or not sources_raw:
        raise WorkOrderError(f"{ctx}.sources 必须是非空列表")
    sources = []
    src_ids = set()
    for i, s in enumerate(sources_raw):
        sid = str(_require(s, "id", f"{ctx}.sources[{i}]"))
        name = str(s.get("name", sid))
        if sid in src_ids:
            raise WorkOrderError(f"{ctx} 源图 id 重复：{sid}")
        src_ids.add(sid)
        sources.append({"id": sid, "name": name})

    des = _require(data, "eye_sources", ctx)
    default_eye_sources = {"L": str(_require(des, "L", f"{ctx}.eye_sources")),
                           "R": str(_require(des, "R", f"{ctx}.eye_sources"))}
    for eye in ("L", "R"):
        if default_eye_sources[eye] not in src_ids:
            raise WorkOrderError(
                f"{ctx} eye_sources.{eye}={default_eye_sources[eye]!r} 不在 sources 中")

    wins_raw = _require(data, "windows", ctx)
    if not isinstance(wins_raw, list) or len(wins_raw) < 1:
        raise WorkOrderError(f"{ctx}.windows 至少需要一个检验小窗")

    windows: list[Window] = []
    wids = set()
    for i, wd in enumerate(wins_raw):
        wctx = f"{ctx}.windows[{i}]"
        wid = str(_require(wd, "window_id", wctx))
        if wid in wids:
            raise WorkOrderError(f"{ctx} 小窗 id 重复：{wid}")
        wids.add(wid)
        side = str(wd.get("side", "center"))
        xw = _num(wd, "x_mm", wctx)

        cal_raw = _require(wd, "calibration", wctx)
        nodes_raw = _require(cal_raw, "nodes", f"{wctx}.calibration")
        if not isinstance(nodes_raw, list) or len(nodes_raw) < 2:
            raise WorkOrderError(f"{wctx}.calibration.nodes 至少两个节点")
        calib = []
        last_theta = -math.inf
        for j, nd in enumerate(nodes_raw):
            th = _num(nd, "theta_deg", f"{wctx}.calibration.nodes[{j}]")
            uu = _num(nd, "u_mm", f"{wctx}.calibration.nodes[{j}]")
            if th < last_theta:
                raise WorkOrderError(f"{wctx} 标定节点 theta 必须升序（节点 {j}）")
            last_theta = th
            calib.append(CalibNode(th, uu))

        opt = _require(wd, "optics", wctx)
        prof_raw = _require(opt, "profiles", f"{wctx}.optics")
        if not isinstance(prof_raw, dict) or not prof_raw:
            raise WorkOrderError(f"{wctx}.optics.profiles 必须是非空对象")
        profiles: dict[str, list[tuple[float, float]]] = {}
        for sid, pts in prof_raw.items():
            if sid not in src_ids:
                raise WorkOrderError(
                    f"{wctx} 响应曲线引用了未声明源图 {sid!r}")
            if not isinstance(pts, list) or len(pts) < 2:
                raise WorkOrderError(f"{wctx}.profiles.{sid} 至少两个点")
            curve = []
            last_u = -math.inf
            for j, p in enumerate(pts):
                if not (isinstance(p, list) and len(p) == 2):
                    raise WorkOrderError(f"{wctx}.profiles.{sid}[{j}] 必须是 [u, t]")
                uu = float(p[0]); tt = float(p[1])
                if not (math.isfinite(uu) and math.isfinite(tt)):
                    raise WorkOrderError(f"{wctx}.profiles.{sid}[{j}] 非有限")
                if uu < last_u:
                    raise WorkOrderError(f"{wctx}.profiles.{sid} 的 u 必须升序")
                if not (0.0 <= tt <= 1.0):
                    raise WorkOrderError(f"{wctx}.profiles.{sid}[{j}] 透过量应在 [0,1]")
                last_u = uu
                curve.append((uu, tt))
            profiles[str(sid)] = curve

        period = opt.get("period_mm")
        if period is not None:
            period = _num(opt, "period_mm", f"{wctx}.optics", positive=True)

        leak = None
        leak_raw = wd.get("edge_leak")
        if leak_raw:
            lside = str(_require(leak_raw, "side", f"{wctx}.edge_leak"))
            if lside not in ("high", "low"):
                raise WorkOrderError(f"{wctx}.edge_leak.side 必须是 high/low")
            us = _num(leak_raw, "u_start", f"{wctx}.edge_leak")
            ue = _num(leak_raw, "u_edge", f"{wctx}.edge_leak")
            mx = _num(leak_raw, "max_transmission", f"{wctx}.edge_leak", nonneg=True)
            if lside == "high" and ue <= us:
                raise WorkOrderError(f"{wctx}.edge_leak high 侧要求 u_edge > u_start")
            if lside == "low" and ue >= us:
                raise WorkOrderError(f"{wctx}.edge_leak low 侧要求 u_edge < u_start")
            if mx > 1.0:
                raise WorkOrderError(f"{wctx}.edge_leak.max_transmission 应在 [0,1]")
            leak = EdgeLeak(lside, us, ue, mx)

        eye_src = wd.get("eye_sources", {}) or {}
        eye_sources = {
            "L": str(eye_src.get("L", default_eye_sources["L"])),
            "R": str(eye_src.get("R", default_eye_sources["R"])),
        }
        for eye in ("L", "R"):
            if eye_sources[eye] not in src_ids:
                raise WorkOrderError(
                    f"{wctx} eye_sources.{eye}={eye_sources[eye]!r} 不在 sources 中")

        windows.append(Window(wid, side, xw, calib, profiles, period, leak, eye_sources))

    return WorkOrder(wo_id, title, D, ipd, (s0, s1), eps, t_min, c_max,
                     sources, default_eye_sources, windows, data)


# ---------------------------------------------------------------------------
# 几何 / 标定 / 光学
# ---------------------------------------------------------------------------

def eye_x_mm(s_mm: float, eye: str, ipd_mm: float) -> float:
    """站位坐标 s 为双眼连线中点；L 眼在 -ipd/2，R 眼在 +ipd/2。"""
    return s_mm + (-0.5 if eye == "L" else 0.5) * ipd_mm


def angle_for(s_mm: float, eye: str, w: Window, wo: WorkOrder) -> float:
    xe = eye_x_mm(s_mm, eye, wo.eye_spacing_mm)
    return math.degrees(math.atan2(w.x_mm - xe, wo.distance_mm))


def piecewise_linear(points: list[tuple[float, float]], x: float) -> float | None:
    """升序折线上的分段线性插值；超出端点返回 None（调用方按标定外处理）。"""
    if x < points[0][0] or x > points[-1][0]:
        return None
    if x == points[-1][0]:
        return points[-1][1]
    lo, hi = 0, len(points) - 1
    while hi - lo > 1:
        mid = (lo + hi) // 2
        if points[mid][0] <= x:
            lo = mid
        else:
            hi = mid
    x0, y0 = points[lo]
    x1, y1 = points[hi]
    if x1 == x0:
        return y0
    t = (x - x0) / (x1 - x0)
    return y0 + t * (y1 - y0)


def wrap_periodic(u: float, period: float) -> float:
    """把 u 折到 [-period/2, period/2)。"""
    half = period * 0.5
    return ((u + half) % period) - half


def profile_transmission(w: Window, src: str, u_raw: float) -> float | None:
    curve = w.profiles[src]
    u = wrap_periodic(u_raw, w.period_mm) if w.period_mm else u_raw
    return piecewise_linear(curve, u)


def edge_leak_transmission(w: Window, u_raw: float) -> float:
    """半柱漏光量（绝对透过，0..max）。"""
    leak = w.edge_leak
    if leak is None:
        return 0.0
    if leak.side == "high":
        if u_raw <= leak.u_start:
            return 0.0
        if u_raw >= leak.u_edge:
            return leak.max_transmission
        t = (u_raw - leak.u_start) / (leak.u_edge - leak.u_start)
    else:  # low：u 越小越靠近切边
        if u_raw >= leak.u_start:
            return 0.0
        if u_raw <= leak.u_edge:
            return leak.max_transmission
        t = (leak.u_start - u_raw) / (leak.u_start - leak.u_edge)
    return leak.max_transmission * max(0.0, min(1.0, t))


@dataclass
class ConstraintEval:
    s_mm: float
    eye: str
    window_id: str
    theta_deg: float | None
    u_mm: float | None
    target_src: str
    transmissions: dict[str, float]      # 各源图透过量（不含漏光）
    leak: float                          # 半柱漏光透过量
    target_T: float | None               # 目标源图透光
    crosstalk: float | None              # 串入比（错误源+漏光）/总透过
    calibration_ok: bool

    def pass_transmittance(self, t_min: float) -> bool:
        return self.target_T is not None and self.target_T >= t_min - EPS_METRIC

    def pass_crosstalk(self, c_max: float) -> bool:
        return self.crosstalk is not None and self.crosstalk <= c_max + EPS_METRIC

    def passed(self, wo: WorkOrder) -> bool:
        return self.calibration_ok and self.pass_transmittance(wo.min_transmittance) \
            and self.pass_crosstalk(wo.max_crosstalk)


def evaluate_constraint(wo: WorkOrder, w: Window, eye: str, s: float) -> ConstraintEval:
    theta = angle_for(s, eye, w, wo)
    u = piecewise_linear([(n.theta_deg, n.u_mm) for n in w.calib], theta)
    target = w.eye_sources[eye]
    if u is None:
        return ConstraintEval(s, eye, w.wid, theta, None, target, {}, 0.0,
                              None, None, False)
    trans: dict[str, float] = {}
    for src in w.profiles:
        tv = profile_transmission(w, src, u)
        trans[src] = 0.0 if tv is None else tv
    leak = edge_leak_transmission(w, u)
    t_T = trans.get(target, 0.0)
    total = sum(trans.values()) + leak
    wrong = sum(v for k, v in trans.items() if k != target) + leak
    # 分母加极小底：零透过死区里串入比无定义，此时透光约束必然不合格；
    # 加底可避免指标在曲线端点跳变产生伪根。正常工作区 total≫1e-9，比值不变。
    c = (wrong / (total + 1e-9)) if total > 1e-12 else 0.0
    return ConstraintEval(s, eye, w.wid, theta, u, target, trans, leak,
                          t_T, c, True)


def all_constraints(wo: WorkOrder, s: float) -> list[ConstraintEval]:
    out = []
    for w in wo.windows:
        for eye in ("L", "R"):
            out.append(evaluate_constraint(wo, w, eye, s))
    return out


def global_pass(wo: WorkOrder, s: float) -> bool:
    return all(ev.passed(wo) for ev in all_constraints(wo, s))


# ---------------------------------------------------------------------------
# 余量函数与求根
# ---------------------------------------------------------------------------

def margin_transmittance(wo: WorkOrder, w: Window, eye: str, s: float) -> float:
    ev = evaluate_constraint(wo, w, eye, s)
    if not ev.calibration_ok or ev.target_T is None:
        return MISSING_MARGIN
    return ev.target_T - wo.min_transmittance


def margin_crosstalk(wo: WorkOrder, w: Window, eye: str, s: float) -> float:
    ev = evaluate_constraint(wo, w, eye, s)
    if not ev.calibration_ok or ev.crosstalk is None:
        return MISSING_MARGIN
    return wo.max_crosstalk - ev.crosstalk


def bisect_root(fn: Callable[[float], float], a: float, b: float,
                fa: float | None = None, fb: float | None = None) -> float:
    if fa is None:
        fa = fn(a)
    if fb is None:
        fb = fn(b)
    if fa == 0.0:
        return a
    if fb == 0.0:
        return b
    if fa * fb > 0:
        # 退化情况：调用方保证异号；这里用安全兜底
        return (a + b) * 0.5
    lo, hi = a, b
    flo, fhi = fa, fb
    for _ in range(ROOT_MAX_ITERS):
        mid = (lo + hi) * 0.5
        fm = fn(mid)
        if abs(mid - lo) < ROOT_TOL_MM or fm == 0.0:
            return mid
        if flo * fm <= 0:
            hi, fhi = mid, fm
        else:
            lo, flo = mid, fm
    return (lo + hi) * 0.5


def root_is_continuous_zero(fn: Callable[[float], float], r: float) -> bool:
    """甄别“伪根”：零透过死区边缘的串入比会在曲线端点处跳变，
    二分法会收敛到跳变位置而非真正的阈值穿越。真根处余量连续且
    局部变化平缓；跳变点两侧采样差值接近 O(1)。"""
    if abs(fn(r)) > 1e-3:
        return False
    d = 1e-4
    try:
        left, right = fn(r - d), fn(r + d)
    except Exception:
        return False
    return abs(right - left) <= 0.25


@dataclass
class RootRecord:
    s_mm: float
    eye: str
    window_id: str
    metric: str            # "transmittance" | "crosstalk"
    value: float           #  Crossing 处指标实测值
    threshold: float
    at_calib_edge: bool = False


def find_roots_for_margin(wo: WorkOrder, w: Window, eye: str, metric: str,
                          s0: float, s1: float, step: float) -> list[RootRecord]:
    if metric == "transmittance":
        fn = lambda s: margin_transmittance(wo, w, eye, s)
        threshold = wo.min_transmittance
    else:
        fn = lambda s: margin_crosstalk(wo, w, eye, s)
        threshold = wo.max_crosstalk

    n = max(2, int(math.ceil((s1 - s0) / step)))
    xs = [s0 + (s1 - s0) * i / n for i in range(n + 1)]
    ys = [fn(x) for x in xs]

    roots: list[RootRecord] = []

    def make_record(s: float) -> RootRecord:
        ev = evaluate_constraint(wo, w, eye, s)
        if metric == "transmittance":
            val = ev.target_T if ev.target_T is not None else float("nan")
            edge = not ev.calibration_ok
        else:
            val = ev.crosstalk if ev.crosstalk is not None else float("nan")
            edge = not ev.calibration_ok
        # 标定边界检测：角度贴到标定节点端点
        at_edge = False
        if ev.calibration_ok and ev.theta_deg is not None:
            th_min = w.calib[0].theta_deg
            th_max = w.calib[-1].theta_deg
            if abs(ev.theta_deg - th_min) < 1e-6 or abs(ev.theta_deg - th_max) < 1e-6:
                at_edge = True
        return RootRecord(round(s, 9), eye, w.wid, metric, val, threshold, at_edge or edge)

    for i in range(n):
        a, b = xs[i], xs[i + 1]
        ma, mb = ys[i], ys[i + 1]
        if ma == 0.0:
            rec = make_record(a)
            if not roots or abs(roots[-1].s_mm - rec.s_mm) > CLUSTER_TOL_MM:
                roots.append(rec)
        if ma * mb < 0:
            r = bisect_root(fn, a, b, ma, mb)
            if root_is_continuous_zero(fn, r):
                roots.append(make_record(r))
        if mb == 0.0 and i == n - 1:
            roots.append(make_record(b))

    # 合并同位置重复（同一根被相邻格点/两条路径记录）
    roots.sort(key=lambda r: r.s_mm)
    merged: list[RootRecord] = []
    for r in roots:
        if merged and abs(r.s_mm - merged[-1].s_mm) <= CLUSTER_TOL_MM \
                and r.eye == merged[-1].eye and r.window_id == merged[-1].window_id \
                and r.metric == merged[-1].metric:
            continue
        merged.append(r)
    return merged


def enumerate_roots(wo: WorkOrder, step: float = SCAN_STEP_MM) -> list[RootRecord]:
    s0, s1 = wo.segment_mm
    records: list[RootRecord] = []
    for w in wo.windows:
        for eye in ("L", "R"):
            for metric in ("transmittance", "crosstalk"):
                records.extend(find_roots_for_margin(wo, w, eye, metric, s0, s1, step))
    records.sort(key=lambda r: (r.s_mm, r.window_id, r.eye, r.metric))
    return records


# ---------------------------------------------------------------------------
# 段装配与端点限制
# ---------------------------------------------------------------------------

@dataclass
class LimitInfo:
    eye: str
    window_id: str
    side: str
    metric: str
    actual: float
    threshold: float
    margin: float          # pass 余量（>0 合格）
    theta_deg: float | None
    u_mm: float | None
    target_src: str
    leak: float

    def to_dict(self) -> dict[str, Any]:
        return asdict(self)


def tightest_limit(wo: WorkOrder, s: float) -> LimitInfo:
    """站位 s 处全部约束中余量最小（最紧）的那条，即该点的实际限制。"""
    best: LimitInfo | None = None
    best_m = math.inf
    for w in wo.windows:
        for eye in ("L", "R"):
            ev = evaluate_constraint(wo, w, eye, s)
            mT = (ev.target_T - wo.min_transmittance) if ev.calibration_ok and ev.target_T is not None else MISSING_MARGIN
            mC = (wo.max_crosstalk - ev.crosstalk) if ev.calibration_ok and ev.crosstalk is not None else MISSING_MARGIN
            for metric, m, actual, thr in (
                ("transmittance", mT, ev.target_T if ev.target_T is not None else float("nan"), wo.min_transmittance),
                ("crosstalk", mC, ev.crosstalk if ev.crosstalk is not None else float("nan"), wo.max_crosstalk),
            ):
                if m < best_m:
                    best_m = m
                    best = LimitInfo(eye, w.wid, w.side, metric, actual, thr, m,
                                     ev.theta_deg, ev.u_mm, ev.target_src, ev.leak)
    assert best is not None
    return best


def crossing_limits_at(roots: list[RootRecord], s: float,
                       tol: float = 1e-4) -> list[RootRecord]:
    return [r for r in roots if abs(r.s_mm - s) <= tol]


@dataclass
class Segment:
    seg_id: str
    start_mm: float
    end_mm: float
    width_mm: float
    start_kind: str        # "threshold" | "line_edge"
    end_kind: str
    start_limits: list[LimitInfo]   # 端点处的限制约束（根交叉记录优先）
    end_limits: list[LimitInfo]
    start_root_records: list[RootRecord]
    end_root_records: list[RootRecord]
    verdict: str            # "firm" | "pending"
    certified_start_mm: float | None
    certified_end_mm: float | None
    certified_width_mm: float | None
    pending_zones: list[dict[str, Any]]
    peak_margin: float      # 段内全局最小余量的最大值（“最勉强”程度）

    def to_dict(self) -> dict[str, Any]:
        d = asdict(self)
        return d


def _limit_from_root(wo: WorkOrder, r: RootRecord) -> LimitInfo:
    w = next(w for w in wo.windows if w.wid == r.window_id)
    ev = evaluate_constraint(wo, w, r.eye, r.s_mm)
    if r.metric == "transmittance":
        m = r.value - r.threshold
    else:
        m = r.threshold - r.value
    return LimitInfo(r.eye, r.window_id, w.side, r.metric, r.value, r.threshold, m,
                     ev.theta_deg, ev.u_mm, ev.target_src, ev.leak)


def find_peak_margin(wo: WorkOrder, a: float, b: float,
                     grid_step: float = 0.1) -> tuple[float, float]:
    """在 [a,b] 上求 M(s)=min 所有余量 的最大值（粗网格 + 局部加密）。"""
    n = max(2, int(math.ceil((b - a) / grid_step)))
    xs = [a + (b - a) * i / n for i in range(n + 1)]

    def M2(s: float) -> float:
        vals = []
        for w in wo.windows:
            for e in ("L", "R"):
                vals.append(margin_transmittance(wo, w, e, s))
                vals.append(margin_crosstalk(wo, w, e, s))
        return min(vals)

    best_s, best_m = a, M2(a)
    for x in xs[1:]:
        m = M2(x)
        if m > best_m:
            best_s, best_m = x, m
    # 局部加密 ±grid_step
    lo = max(a, best_s - grid_step)
    hi = min(b, best_s + grid_step)
    for i in range(401):
        x = lo + (hi - lo) * i / 400
        m = M2(x)
        if m > best_m:
            best_s, best_m = x, m
    return best_s, best_m


def eye_best_position(wo: WorkOrder, eye: str, grid_step: float = 0.25) -> tuple[float, float]:
    """该眼“各自最佳处”：最大化该眼在全部小窗上的最差目标源图透光
    min_w T_target（即该眼对所有检验小窗的源图对准最佳的站位）。
    返回 (s, 该点最差目标透光)。"""
    s0, s1 = wo.segment_mm

    def MT(s: float) -> float:
        vals = []
        for w in wo.windows:
            ev = evaluate_constraint(wo, w, eye, s)
            vals.append(ev.target_T if ev.calibration_ok and ev.target_T is not None else -1.0)
        return min(vals)

    n = max(2, int(math.ceil((s1 - s0) / grid_step)))
    xs = [s0 + (s1 - s0) * i / n for i in range(n + 1)]
    best_s, best_m = xs[0], MT(xs[0])
    for x in xs[1:]:
        m = MT(x)
        if m > best_m + 1e-12:
            best_s, best_m = x, m
    lo = max(s0, best_s - grid_step)
    hi = min(s1, best_s + grid_step)
    for i in range(801):
        x = lo + (hi - lo) * i / 800
        m = MT(x)
        if m > best_m + 1e-12:
            best_s, best_m = x, m
    return best_s, best_m


def analyze(wo: WorkOrder, scan_step: float = SCAN_STEP_MM) -> dict[str, Any]:
    s0, s1 = wo.segment_mm
    eps = wo.endpoint_error_mm

    roots = enumerate_roots(wo, scan_step)
    root_positions = sorted({round(r.s_mm, 9) for r in roots})
    crit = sorted({s0, s1, *root_positions})
    # 去掉与端点重合的冗余
    crit = [c for i, c in enumerate(crit) if i == 0 or abs(c - crit[i - 1]) > 1e-7]

    # 原子区间分类，装配连续合格段
    atomic: list[tuple[float, float, bool]] = []
    for i in range(len(crit) - 1):
        a, b = crit[i], crit[i + 1]
        mid = 0.5 * (a + b)
        atomic.append((a, b, global_pass(wo, mid)))

    raw_segments: list[tuple[float, float]] = []
    i = 0
    while i < len(atomic):
        if not atomic[i][2]:
            i += 1
            continue
        a = atomic[i][0]
        j = i
        while j + 1 < len(atomic) and atomic[j + 1][2]:
            j += 1
        b = atomic[j][1]
        raw_segments.append((a, b))
        i = j + 1

    # 若端点本身恰为根且数值上合格，段边界按根位置（已是 crit）处理
    segments: list[Segment] = []
    for idx, (L, R) in enumerate(raw_segments, start=1):
        width = R - L
        left_roots = crossing_limits_at(roots, L)
        right_roots = crossing_limits_at(roots, R)
        start_kind = "threshold" if any(abs(r.s_mm - L) <= CLUSTER_TOL_MM
                                        and abs(L - s0) > CLUSTER_TOL_MM
                                        for r in left_roots) else "line_edge"
        end_kind = "threshold" if any(abs(r.s_mm - R) <= CLUSTER_TOL_MM
                                      and abs(R - s1) > CLUSTER_TOL_MM
                                      for r in right_roots) else "line_edge"
        # 与工单线段端点重合时统一记 line_edge（即使附近有根）
        if abs(L - s0) <= CLUSTER_TOL_MM:
            start_kind = "line_edge"
        if abs(R - s1) <= CLUSTER_TOL_MM:
            end_kind = "line_edge"

        if left_roots:
            start_limits = [_limit_from_root(wo, r) for r in
                            sorted(left_roots, key=lambda r: abs(_limit_from_root(wo, r).margin))]
        else:
            start_limits = [tightest_limit(wo, L)]
        if right_roots:
            end_limits = [_limit_from_root(wo, r) for r in
                          sorted(right_roots, key=lambda r: abs(_limit_from_root(wo, r).margin))]
        else:
            end_limits = [tightest_limit(wo, R)]

        _, peak_m = find_peak_margin(wo, L, R)

        # ---- 端点位置误差 eps 的合格/待查判定 ----
        # 规则（见 README）：
        #  每个阈值边界 b 周围 ±eps 为“边界不确定带”：实际脚印位置的端点误差
        #  可能把站位推过阈值，模型下无法区分合格与未知 -> 该带只报待查。
        #  名义合格段向内各缩 eps 得到“保证可签段”；若缩后为空（width <= 2eps），
        #  整段都落在边界不确定范围内 -> 整段 verdict=pending（待查，不签）。
        pending_zones: list[dict[str, Any]] = []
        if start_kind == "threshold":
            z_hi = min(L + eps, R)
            if z_hi > L:
                pending_zones.append({
                    "boundary": "start", "from_mm": round(L, 6), "to_mm": round(z_hi, 6),
                    "reason": f"左端阈值边界 ±{eps:g}mm 端点误差带跨越合格/不合格，合格与未知不可区分，报待查",
                    "limit": start_limits[0].to_dict(),
                })
        else:
            pending_zones.append({
                "boundary": "start", "from_mm": round(L, 6), "to_mm": round(min(L + eps, R), 6),
                "reason": f"工单允许线段端点内缩 {eps:g}mm（脚印端点误差），此带内不签",
                "limit": start_limits[0].to_dict(),
            })
        if end_kind == "threshold":
            z_lo = max(R - eps, L)
            if R > z_lo:
                pending_zones.append({
                    "boundary": "end", "from_mm": round(z_lo, 6), "to_mm": round(R, 6),
                    "reason": f"右端阈值边界 ±{eps:g}mm 端点误差带跨越合格/不合格，合格与未知不可区分，报待查",
                    "limit": end_limits[0].to_dict(),
                })
        else:
            pending_zones.append({
                "boundary": "end", "from_mm": round(max(R - eps, L), 6), "to_mm": round(R, 6),
                "reason": f"工单允许线段端点内缩 {eps:g}mm（脚印端点误差），此带内不签",
                "limit": end_limits[0].to_dict(),
            })

        cert_L = L + eps
        cert_R = R - eps
        if width > 2.0 * eps + 1e-9:
            verdict = "firm"
            certified = (round(cert_L, 6), round(cert_R, 6), round(cert_R - cert_L, 6))
        else:
            verdict = "pending"
            certified = None
            # 整段升级为待查带
            pending_zones = [{
                "boundary": "whole_segment", "from_mm": round(L, 6), "to_mm": round(R, 6),
                "reason": (f"段宽 {width:.2f}mm <= 2×端点误差 {2*eps:g}mm，"
                           f"端点误差可使整段跨越阈值，无法区分合格与未知，整段报待查、不标脚印"),
                "start_limit": start_limits[0].to_dict(),
                "end_limit": end_limits[0].to_dict(),
            }]

        seg = Segment(
            seg_id=f"S{idx}", start_mm=round(L, 6), end_mm=round(R, 6),
            width_mm=round(width, 6), start_kind=start_kind, end_kind=end_kind,
            start_limits=start_limits, end_limits=end_limits,
            start_root_records=left_roots, end_root_records=right_roots,
            verdict=verdict,
            certified_start_mm=None if certified is None else certified[0],
            certified_end_mm=None if certified is None else certified[1],
            certified_width_mm=None if certified is None else certified[2],
            pending_zones=pending_zones, peak_margin=round(peak_m, 6),
        )
        segments.append(seg)

    best_L = eye_best_position(wo, "L")
    best_R = eye_best_position(wo, "R")

    return {
        "work_order_id": wo.wo_id,
        "title": wo.title,
        "model_convention": {
            "coordinate": "s 为双眼连线中点（脚印中心）沿站位线的横向坐标，与小窗 x_mm 同轴同方向",
            "eye_positions_mm": {"L": "s - eye_spacing/2", "R": "s + eye_spacing/2"},
            "angle_deg": "atan2(x_window - x_eye, viewing_distance)，相对展板法线",
            "calibration": "分段线性插值 theta_deg -> u_mm；标定范围外按不合格处理",
            "metrics": "T=目标源图响应透过量；C=(非目标源透过+半柱漏光)/总透过",
            "tolerance_rule": (
                f"端点误差 eps={eps:g}mm：阈值边界两侧各 eps 的带为待查带；"
                "名义合格段内缩 eps 得保证可签段；段宽<=2eps 时整段待查"),
        },
        "parameters": {
            "viewing_distance_mm": wo.distance_mm,
            "eye_spacing_mm": wo.eye_spacing_mm,
            "standing_segment_mm": list(wo.segment_mm),
            "endpoint_error_mm": wo.endpoint_error_mm,
            "min_transmittance": wo.min_transmittance,
            "max_crosstalk": wo.max_crosstalk,
            "scan_step_mm": scan_step,
        },
        "sources": wo.sources,
        "eye_sources": wo.default_eye_sources,
        "windows": [
            {"window_id": w.wid, "side": w.side, "x_mm": w.x_mm,
             "eye_sources": w.eye_sources,
             "calib_nodes": [{"theta_deg": n.theta_deg, "u_mm": n.u_mm} for n in w.calib],
             "period_mm": w.period_mm,
             "edge_leak": None if w.edge_leak is None else asdict(w.edge_leak)}
            for w in wo.windows
        ],
        "eye_best": {
            "L": {"s_mm": round(best_L[0], 4), "worst_target_T": round(best_L[1], 6)},
            "R": {"s_mm": round(best_R[0], 4), "worst_target_T": round(best_R[1], 6)},
            "separation_mm": round(abs(best_L[0] - best_R[0]), 4),
        },
        "roots": [root_to_dict(r) for r in roots],
        "segments": [segment_to_dict(s) for s in segments],
        "any_pass": bool(segments),
    }


def root_to_dict(r: RootRecord) -> dict[str, Any]:
    return {"s_mm": r.s_mm, "eye": r.eye, "window_id": r.window_id,
            "metric": r.metric, "actual": round(r.value, 8) if math.isfinite(r.value) else None,
            "threshold": r.threshold, "at_calib_edge": r.at_calib_edge}


def segment_to_dict(s: Segment) -> dict[str, Any]:
    d = s.to_dict()
    d["start_limits"] = [li.to_dict() for li in s.start_limits]
    d["end_limits"] = [li.to_dict() for li in s.end_limits]
    d["start_root_records"] = [root_to_dict(r) for r in s.start_root_records]
    d["end_root_records"] = [root_to_dict(r) for r in s.end_root_records]
    return d


# ---------------------------------------------------------------------------
# Markdown 报告
# ---------------------------------------------------------------------------

METRIC_CN = {"transmittance": "最低透光 T", "crosstalk": "最高串入 C"}
EYE_CN = {"L": "左眼", "R": "右眼"}


def _fmt(v: float, nd: int = 4) -> str:
    if v is None or (isinstance(v, float) and (math.isnan(v) or math.isinf(v))):
        return "—"
    return f"{v:.{nd}f}"


def render_markdown(report: dict[str, Any]) -> str:
    p = report["parameters"]
    lines: list[str] = []
    a = lines.append
    a(f"# 脚印站位分析：{report['title']}（工单 {report['work_order_id']}）")
    a("")
    a("## 1. 工单条件")
    a("")
    a(f"- 观看距离 D = {p['viewing_distance_mm']:g} mm；眼间距 b = {p['eye_spacing_mm']:g} mm")
    a(f"- 允许站位线段 s ∈ [{p['standing_segment_mm'][0]:g}, {p['standing_segment_mm'][1]:g}] mm（s 为双眼中点/脚印中心横向坐标）")
    a(f"- 最低透光 T_min = {p['min_transmittance']:g}；最高串入 C_max = {p['max_crosstalk']:g}")
    a(f"- 端点位置误差 ε = {p['endpoint_error_mm']:g} mm")
    es = report["eye_sources"]
    a(f"- 两眼应看源图：左眼 → `{es['L']}`；右眼 → `{es['R']}`（各小窗可在工单内覆盖）")
    a(f"- 检验小窗 {len(report['windows'])} 个：" +
      "、".join(f"{w['window_id']}({w['side']}, x={w['x_mm']:g})" for w in report["windows"]))
    a("")
    a("## 2. 两眼各自最佳处")
    a("")
    eb = report["eye_best"]
    a(f"- 左眼最佳对准站位 s_L* = **{eb['L']['s_mm']:.2f} mm**（该眼四窗最差目标透光 {eb['L']['worst_target_T']:.3f}）")
    a(f"- 右眼最佳对准站位 s_R* = **{eb['R']['s_mm']:.2f} mm**（该眼四窗最差目标透光 {eb['R']['worst_target_T']:.3f}）")
    a(f"- 两眼各自最佳处相隔 **{eb['separation_mm']:.2f} mm**")
    a("")
    a("## 3. 可用站位段（所有眼 × 所有小窗同时通过；中间未通过处不连接）")
    a("")
    if not report["segments"]:
        a("**没有任何站位同时满足全部约束。**")
    for seg in report["segments"]:
        verdict_cn = {"firm": "✅ 可签（含 ε 内缩保证段）", "pending": "⚠️ 待查（整段）"}[seg["verdict"]]
        a(f"### 段 {seg['seg_id']}：s ∈ [{seg['start_mm']:.2f}, {seg['end_mm']:.2f}] mm，宽 {seg['width_mm']:.2f} mm —— {verdict_cn}")
        a("")
        a("| 端 | 边界类型 | 限制眼 | 限制小窗 | 指标 | 实测 | 阈值 | 余量 | 半柱漏光 |")
        a("| --- | --- | --- | --- | --- | --- | --- | --- | --- |")
        for end_key, kind_cn in (("start", "左端"), ("end", "右端")):
            kind = seg[f"{end_key}_kind"]
            kind_txt = {"threshold": "阈值交叉", "line_edge": "工单线段端"}[kind]
            for li in seg[f"{end_key}_limits"]:
                margin = li['margin']
                if abs(margin) < 5e-5:
                    margin = 0.0
                a(f"| {kind_cn} | {kind_txt} | {EYE_CN[li['eye']]}({li['eye']}) | "
                  f"{li['window_id']}（{li['side']}） | {METRIC_CN[li['metric']]} | "
                  f"{_fmt(li['actual'], 4)} | {_fmt(li['threshold'], 4)} | {margin:+.4f} | "
                  f"{li.get('leak', 0.0):.4f} |")
        a("")
        if seg["verdict"] == "firm":
            a(f"- ε 判定：名义段宽 {seg['width_mm']:.2f} mm > 2ε={2*p['endpoint_error_mm']:g} mm；"
              f"保证可签脚印段 **[{seg['certified_start_mm']:.2f}, {seg['certified_end_mm']:.2f}] mm**"
              f"（宽 {seg['certified_width_mm']:.2f} mm，两端各内缩 ε={p['endpoint_error_mm']:g} mm）。")
        else:
            a(f"- ε 判定：名义段宽 {seg['width_mm']:.2f} mm ≤ 2ε={2*p['endpoint_error_mm']:g} mm，"
              "端点误差范围内无法区分合格与未知，**该段只报待查，不标脚印**。")
        a(f"- 段内全局最小余量峰值（最勉强程度）= {seg['peak_margin']:+.4f}")
        for z in seg["pending_zones"]:
            if z["boundary"] == "whole_segment":
                a(f"- ⚠️ 待查带 [{z['from_mm']:.2f}, {z['to_mm']:.2f}] mm：{z['reason']}")
            else:
                a(f"- 待查边界带 {z['boundary']} [{z['from_mm']:.2f}, {z['to_mm']:.2f}] mm：{z['reason']}")
        a("")
    a("## 4. 全部阈值根（审计用）")
    a("")
    a("| s (mm) | 眼 | 小窗 | 指标 | 交叉实测 | 阈值 | 标定边界 |")
    a("| --- | --- | --- | --- | --- | --- | --- |")
    for r in report["roots"]:
        a(f"| {r['s_mm']:.3f} | {EYE_CN[r['eye']]} | {r['window_id']} | {METRIC_CN[r['metric']]} | "
          f"{_fmt(r['actual'], 5)} | {_fmt(r['threshold'], 4)} | {'是' if r['at_calib_edge'] else ''} |")
    a("")
    return "\n".join(lines)


# ---------------------------------------------------------------------------
# CLI
# ---------------------------------------------------------------------------

def cmd_analyze(args: argparse.Namespace) -> int:
    wo = load_work_order(args.work_order)
    report = analyze(wo)
    out_json = args.out_json or os.path.join("out", f"{wo.wo_id}.report.json")
    out_md = args.out_md or os.path.join("out", f"{wo.wo_id}.report.md")
    os.makedirs(os.path.dirname(os.path.abspath(out_json)), exist_ok=True)
    os.makedirs(os.path.dirname(os.path.abspath(out_md)), exist_ok=True)
    with open(out_json, "w", encoding="utf-8") as fh:
        json.dump(report, fh, ensure_ascii=False, indent=2)
    md = render_markdown(report)
    with open(out_md, "w", encoding="utf-8") as fh:
        fh.write(md)
    print(f"工单 {wo.wo_id}：{len(report['segments'])} 个合格段；"
          f"JSON -> {out_json}；MD -> {out_md}")
    for seg in report["segments"]:
        print(f"  {seg['seg_id']} [{seg['start_mm']:.2f}, {seg['end_mm']:.2f}] "
              f"宽{seg['width_mm']:.2f} verdict={seg['verdict']}")
        for key in ("start", "end"):
            for li in seg[f"{key}_limits"]:
                print(f"    {key:5s} 限制: {EYE_CN[li['eye']]} {li['window_id']} "
                      f"{METRIC_CN[li['metric']]} T/C={li['actual']:.4f} "
                      f"阈值={li['threshold']:.2f} 余量={li['margin']:+.4f}")
    return 0


def cmd_batch(args: argparse.Namespace) -> int:
    files = sorted(f for f in os.listdir(args.data_dir)
                  if f.endswith(".json") and not f.startswith("."))
    if not files:
        print(f"目录 {args.data_dir} 下没有 JSON 工单", file=sys.stderr)
        return 1
    rc = 0
    for f in files:
        path = os.path.join(args.data_dir, f)
        wo = load_work_order(path)
        report = analyze(wo)
        os.makedirs(args.outdir, exist_ok=True)
        base = os.path.splitext(f)[0]
        with open(os.path.join(args.outdir, base + ".report.json"), "w", encoding="utf-8") as fh:
            json.dump(report, fh, ensure_ascii=False, indent=2)
        with open(os.path.join(args.outdir, base + ".report.md"), "w", encoding="utf-8") as fh:
            fh.write(render_markdown(report))
        print(f"[batch] {f} -> {len(report['segments'])} 段")
        for seg in report["segments"]:
            print(f"    {seg['seg_id']} [{seg['start_mm']:.2f},{seg['end_mm']:.2f}] "
                  f"{seg['verdict']}")
    return rc


def cmd_diagnose(args: argparse.Namespace) -> int:
    wo = load_work_order(args.work_order)
    report = analyze(wo)
    print(json.dumps({k: report[k] for k in ("eye_best", "roots", "segments")},
                     ensure_ascii=False, indent=2))
    return 0


def build_parser() -> argparse.ArgumentParser:
    p = argparse.ArgumentParser(description="柱镜小样展台脚印站位分析")
    sub = p.add_subparsers(dest="cmd", required=True)

    pa = sub.add_parser("analyze", help="分析单个工单")
    pa.add_argument("work_order")
    pa.add_argument("--out-json")
    pa.add_argument("--out-md")
    pa.set_defaults(func=cmd_analyze)

    pb = sub.add_parser("batch", help="批量分析目录下全部工单 JSON")
    pb.add_argument("data_dir")
    pb.add_argument("--outdir", default="out")
    pb.set_defaults(func=cmd_batch)

    pd = sub.add_parser("diagnose", help="打印根与段的诊断 JSON")
    pd.add_argument("work_order")
    pd.set_defaults(func=cmd_diagnose)
    return p


def main(argv: list[str] | None = None) -> int:
    args = build_parser().parse_args(argv)
    try:
        return args.func(args)
    except WorkOrderError as exc:
        print(f"工单错误：{exc}", file=sys.stderr)
        return 2


if __name__ == "__main__":
    sys.exit(main())
