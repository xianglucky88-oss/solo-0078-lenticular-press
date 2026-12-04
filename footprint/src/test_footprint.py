#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""footprint 引擎单元测试（标准库 unittest）。

运行：python3 -I test_footprint.py -v
"""
import math
import os
import sys
import unittest

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)

import footprint as fp  # noqa: E402

DATA_DIR = os.path.abspath(os.path.join(HERE, "..", "data"))


def synth_work_order(*, eps=1.0, tmin=0.6, cmax=0.9, kappa=14.0,
                     seg=(-200.0, 200.0), ipd=0.001, hat=None, period=2.0):
    hat = hat or [[-1.0, 0.0], [-0.4, 0.6], [0.0, 1.0], [0.4, 0.6], [1.0, 0.0]]
    nodes = [{"theta_deg": float(th),
              "u_mm": round(kappa * math.radians(th), 5)}
             for th in range(-30, 31, 10)]
    return fp.parse_work_order({
        "work_order_id": "UNIT", "title": "单元合成",
        "viewing_distance_mm": 700.0, "eye_spacing_mm": ipd,
        "standing_segment_mm": list(seg), "endpoint_error_mm": eps,
        "limits": {"min_transmittance": tmin, "max_crosstalk": cmax},
        "sources": [{"id": "S", "name": "单源"}],
        "eye_sources": {"L": "S", "R": "S"},
        "windows": [{
            "window_id": "W1", "side": "center", "x_mm": 0.0,
            "calibration": {"nodes": nodes},
            "optics": {"period_mm": period, "profiles": {"S": hat}},
            "eye_sources": {"L": "S", "R": "S"},
        }],
    })


class TestGeometry(unittest.TestCase):
    def test_eye_positions_and_angle(self):
        wo = fp.parse_work_order({
            "work_order_id": "g", "title": "g", "viewing_distance_mm": 700,
            "eye_spacing_mm": 64, "standing_segment_mm": [-300, 300],
            "endpoint_error_mm": 5,
            "limits": {"min_transmittance": 0.5, "max_crosstalk": 0.2},
            "sources": [{"id": "A"}], "eye_sources": {"L": "A", "R": "A"},
            "windows": [{"window_id": "W", "x_mm": 0,
                         "calibration": {"nodes": [{"theta_deg": -40, "u_mm": 0},
                                                   {"theta_deg": 40, "u_mm": 1}]},
                         "optics": {"profiles": {"A": [[0, 1], [1, 1]]}}}],
        })
        w = wo.windows[0]
        # s=0：左眼 x=-32，对中心窗角 atan2(32,700)
        self.assertAlmostEqual(fp.angle_for(0, "L", w, wo),
                               math.degrees(math.atan2(32, 700)), places=9)
        self.assertAlmostEqual(fp.angle_for(0, "R", w, wo),
                               math.degrees(math.atan2(-32, 700)), places=9)
        # 同一站位两眼真实角差约 2*atan(32/700)
        d = fp.angle_for(0, "L", w, wo) - fp.angle_for(0, "R", w, wo)
        self.assertAlmostEqual(d, 2 * math.degrees(math.atan2(32, 700)), places=6)


class TestInterpolation(unittest.TestCase):
    def test_piecewise_linear_kink(self):
        pts = [(0.0, 0.0), (10.0, 10.0), (20.0, 30.0)]
        self.assertEqual(fp.piecewise_linear(pts, 5), 5.0)
        self.assertEqual(fp.piecewise_linear(pts, 15), 20.0)  # 折点后斜率 2
        self.assertEqual(fp.piecewise_linear(pts, 20), 30.0)
        self.assertIsNone(fp.piecewise_linear(pts, -1))
        self.assertIsNone(fp.piecewise_linear(pts, 21))

    def test_periodic_wrap_continuity(self):
        hat = [[-1.0, 0.0], [0.0, 1.0], [1.0, 0.0]]
        w = fp.Window("W", "c", 0.0, [], {"S": hat}, None, 2.0, {"L": "S", "R": "S"})
        # u=1 与 u=-1 折到同一相位边界，取值一致（0）
        self.assertAlmostEqual(fp.profile_transmission(w, "S", 1.0), 0.0, places=9)
        self.assertAlmostEqual(fp.profile_transmission(w, "S", -1.0), 0.0, places=9)
        self.assertAlmostEqual(fp.profile_transmission(w, "S", 0.0), 1.0, places=9)


class TestRootFinder(unittest.TestCase):
    def test_analytic_linear_root(self):
        # 直接测二分：m(s) = s - 12.5，根应精确回到 12.5
        r = fp.bisect_root(lambda s: s - 12.5, 0.0, 30.0)
        self.assertAlmostEqual(r, 12.5, places=8)
        # 连续性甄别不应误杀真根
        self.assertTrue(fp.root_is_continuous_zero(lambda s: s - 12.5, 12.5))
        # 跳变点应被甄别为伪根
        jump = lambda s: 0.15 if s < -93.7638 else -0.85
        self.assertFalse(fp.root_is_continuous_zero(jump, -93.763805451))


class TestNoBridgingAndTolerance(unittest.TestCase):
    def test_periodic_two_bands_not_bridged(self):
        wo = synth_work_order(eps=1.0)
        rep = fp.analyze(wo)
        centers = sorted(round(0.5 * (s["start_mm"] + s["end_mm"]), 1)
                         for s in rep["segments"])
        # 周期 100mm、半宽约 20mm：应有 5 段（含线段两端的截边段），
        # 三个内段中心约在 -100/0/100
        self.assertGreaterEqual(len(rep["segments"]), 3)
        interior = [c for c in centers if -150 < c < 150]
        for expected in (-100.0, 0.0, 100.0):
            self.assertTrue(any(abs(c - expected) < 3 for c in interior),
                            f"缺少中心约 {expected} 的段，实际中心 {centers}")
        # 失败间隙中点不得被任何段覆盖、且全局判不合格
        for gap in (-50.0, 50.0):
            self.assertFalse(fp.global_pass(wo, gap))
            self.assertTrue(all(not (s["start_mm"] - 1e-6 <= gap <= s["end_mm"] - 1e-6)
                                for s in rep["segments"]))

    def test_tolerance_rule_pending_vs_firm(self):
        # 同一窄带：eps=1 时段宽 >2eps -> firm 且有保证段
        wo_firm = synth_work_order(eps=1.0, tmin=0.6)
        rep_firm = fp.analyze(wo_firm)
        self.assertTrue(all(s["verdict"] == "firm" and s["certified_width_mm"] is not None
                            for s in rep_firm["segments"]))
        # eps=30（2eps=60 大于各段宽）-> 全部整段待查、不签发保证段
        wo_pend = synth_work_order(eps=30.0, tmin=0.6)
        rep_pend = fp.analyze(wo_pend)
        self.assertTrue(rep_pend["segments"])
        self.assertTrue(all(s["verdict"] == "pending" and s["certified_start_mm"] is None
                            for s in rep_pend["segments"]))

    def test_loaded_fixtures_structure(self):
        for fname, expect_verdict in (
                ("wo_a_far_optima.json", "firm"),
                ("wo_b_barely_pass.json", "pending"),
                ("wo_c_corner_leak.json", "firm")):
            wo = fp.load_work_order(os.path.join(DATA_DIR, fname))
            rep = fp.analyze(wo)
            self.assertEqual(len(rep["segments"]), 1, fname)
            self.assertEqual(rep["segments"][0]["verdict"], expect_verdict, fname)


if __name__ == "__main__":
    unittest.main(verbosity=2)
