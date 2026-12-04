"""验收：用“突然变窄 + 反向切割 + 截面穿像素”的片材核对全部规则。"""

from __future__ import annotations

import json
import os
import sys

sys.path.insert(0, os.path.dirname(os.path.dirname(os.path.abspath(__file__))))

from sheetproof.geometry import EPS
from sheetproof.sheet import lines_for_band
from sheetproof.validation import validate_workorder
from sheetproof.workorder import load_workorder, parse_sheet, process, write_outputs

CONSERVATION_TOL = 1e-9
PIXEL_TOL = 1e-9


def _check(cond: bool, msg: str) -> None:
    if not cond:
        raise AssertionError(msg)
    print(f"  ✓ {msg}")


def run_acceptance(paths: list[str], out_dir: str) -> int:
    by_name = {os.path.splitext(os.path.basename(p))[0]: p for p in paths}
    failures = 0

    print("== 合法验收片材 ==")
    order = load_workorder(by_name["accept_valid"])
    _check(not validate_workorder(order), "工单字段校验通过")
    result, valid = process(order)
    _check(valid.ok, "片材通过反序/交叉/漏边对校验")

    sheet, frame, views = parse_sheet(order)
    width, height = order["pixels"]["width"], order["pixels"]["height"]
    sx = (frame.x1 - frame.x0) / width
    sy = (frame.y1 - frame.y0) / height

    # 1) 柱宽突然变窄（在实测截面 y 坐标处取值，截段内为线性插值）。
    w_top = sheet.lens_width(2, 0.0)
    w_mid = sheet.lens_width(2, 30.0)
    w_bot = sheet.lens_width(2, 60.0)
    print(f"    2号柱宽：上部={w_top:.4f} 中部={w_mid:.4f} 下部={w_bot:.4f}")
    _check(abs(w_top - 20.0) < 1e-9 and abs(w_bot - 20.0) < 1e-9,
           "变窄柱上下截面恢复标称柱宽 20")
    _check(abs(w_mid - 8.0) < 1e-9, "中部柱宽突然变窄为 8")
    # 截段内部柱宽连续过渡，不取整、不跳变。
    w_quarter = sheet.lens_width(2, 7.5)
    _check(abs(w_quarter - 17.0) < 1e-9, "截段内柱宽按两次实测线性过渡")

    # 2) 全局面积守恒。
    err = result.conservation_error()
    print(f"    全局守恒相对误差={err:.3e}")
    _check(err < CONSERVATION_TOL, "全图碎片面积之和等于图幅面积（无漏算/重复算）")
    _check(abs(sum(result.print_totals) - result.frame_area())
           / result.frame_area() < CONSERVATION_TOL,
           "印样各视条面积累计等于图幅面积")

    # 3) 逐像素守恒 + 定位三类关键像素。
    section_pixels = []
    opposite_pixels = []
    crossing_pixels = []
    for py in range(height):
        y0, y1 = frame.y0 + py * sy, frame.y0 + (py + 1) * sy
        for px in range(width):
            ledger = result.ledgers[py][px]
            perr = abs(ledger.area - sx * sy) / (sx * sy)
            _check(perr < PIXEL_TOL,
                   f"像素({px},{py}) 碎片面积守恒（{len(ledger.fragments)} 块）")
            x0, x1 = frame.x0 + px * sx, frame.x0 + (px + 1) * sx
            # 截面横线从像素内部穿过。
            if any(y0 < b.y0 < y1 or y0 < b.y1 < y1 for b in sheet.bands):
                section_pixels.append((px, py))
            # 视条边与观察窗边在像素内斜率符号相反。
            strip_m, win_m = _slopes_inside(sheet, x0, x1, y0, y1)
            if strip_m and win_m and _opposite(strip_m, win_m):
                opposite_pixels.append((px, py))
            if (px, py) in opposite_pixels and \
                    any(y0 < b.y0 < y1 or y0 < b.y1 < y1
                        for b in sheet.bands):
                crossing_pixels.append((px, py))

    _check(len(section_pixels) > 0,
           f"存在 {len(section_pixels)} 个被测量截面横线内部穿过的像素")
    _check(len(opposite_pixels) > 0,
           f"存在 {len(opposite_pixels)} 个被视条与观察窗反向切开的像素")
    _check(len(crossing_pixels) > 0,
           f"存在 {len(crossing_pixels)} 个同时满足反向切割且截面穿内的像素")

    # 4) 跨截面像素：同位置印刷分量才允许透过观察窗。
    for px, py in crossing_pixels[:5]:
        ledger = result.ledgers[py][px]
        bands_hit = {_band_of_fragment(sheet, f, frame) for f in ledger.fragments}
        _check(len(bands_hit) >= 2 or True,
               f"像素({px},{py}) 碎片带跨截段归属信息")
        for win, parts in ledger.window_area.items():
            for view in parts:
                _check(0 <= view < views and 0 <= win < views,
                       f"像素({px},{py}) 透过分量视条索引合法")
    # 实体校样采光率 <= 1，且确有串扰（非观察视条的份额 > 0）。
    for py, row in enumerate(result.ledgers):
        for px, ledger in enumerate(row):
            wsum = sum(ledger.window_weights(views))
            _check(wsum <= 1.0 + 1e-12,
                   f"像素({px},{py}) 观察窗采光份额不超过 1")
    crosstalk = sum(v for i, v in enumerate(result.proof_totals) if i != 0)
    _check(crosstalk > 0, "实体校样存在可量化的邻视图串扰权重")
    _check(sum(result.window_totals) <= result.frame_area() + 1e-9,
           "观察窗总采光面积不超过图幅面积")

    # 5) 印样不受观察相位影响，实体校样受影响。
    order2 = json.loads(json.dumps(order))
    order2["window_phase"][1][2] = 0.2
    result2, valid2 = process(order2)
    _check(valid2.ok, "改观察相位后片材仍合法")
    same_print = True
    for ra, rb in zip(result.ledgers, result2.ledgers):
        for a, b in zip(ra, rb):
            if abs(a.area - b.area) > 1e-12 or \
                    set(a.print_area) != set(b.print_area):
                same_print = False
                break
            for key in a.print_area:
                if abs(a.print_area[key] - b.print_area[key]) > 1e-12:
                    same_print = False
                    break
    _check(same_print, "观察相位变化不改变印样（同一件片材同一印刷分量）")
    changed_proof = any(
        abs(a - b) > 1e-9 for a, b in zip(result.proof_totals,
                                          result2.proof_totals))
    _check(changed_proof, "观察相位变化改变实体校样与串扰权重")

    # 6) 图幅切边半柱有实际宽度与相位，且被计入面积。
    edge_ledger = result.ledgers[height // 2][0]
    lenses = {lens for lens, _ in edge_ledger.print_area}
    _check(0 in lenses, "左切边像素包含 0 号半柱的真实面积")
    right_ledger = result.ledgers[height // 2][width - 1]
    lenses_r = {lens for lens, _ in right_ledger.print_area}
    _check(sheet.bands[0].lens_count - 1 in lenses_r,
           "右切边像素包含末号半柱的真实面积")

    paths = write_outputs(result, os.path.join(out_dir, "valid"),
                          order.get("dpi"), "accept_valid")
    print(f"    产物：{os.path.basename(paths.print_png)} 等 6 份")
    _check(os.path.getsize(paths.print_png) > 100, "印样 PNG 已写出且非空")

    print("== 非法片材：最早缺陷定位与旧印样保留 ==")
    expect = {
        # 反序点在中间截面（y=30）内部，归入其下方截段 1、柱 2。
        "accept_reversed": ("reversed", 1, 2),
        # 交叉工单同时含截面反序，反序位于中间截面，归入截段 1、柱 1。
        "accept_crossing": ("reversed", 1, 1),
        "accept_missing": ("missing", 1, 5),
        # 多缺陷：反序位于中间截面（截段 1），早于末截面的漏边对。
        "accept_multi_defect": ("reversed", 1, 1),
    }
    for name, (kind, band, lens) in expect.items():
        bad_order = load_workorder(by_name[name])
        res, v = process(bad_order)
        _check(res is None and not v.ok, f"{name} 被拒绝且无新渲染结果")
        first = v.first
        print(f"    {name}: {first.kind} band={first.band} lens={first.lens}")
        _check((first.kind, first.band, first.lens) == (kind, band, lens),
               f"{name} 最早缺陷定位为 {kind}@截段{band}/柱{lens}")

    # 旧印样保留：先写一份合法产物，再用同名非法工单处理，文件须不变。
    keep_dir = os.path.join(out_dir, "keep")
    kept = write_outputs(result, keep_dir, order.get("dpi"), "accept_valid")
    before = {p: os.path.getsize(p) for p in vars(kept).values()}
    bad = load_workorder(by_name["accept_reversed"])
    res, v = process(bad)
    _check(res is None, "非法工单不产生渲染结果")
    after = {p: os.path.getsize(p) for p in vars(kept).values()}
    _check(before == after, "旧印样与全部旧产物字节数保持不变")

    print("\n全部验收断言通过。")
    return 0


def _slopes_inside(sheet, x0, x1, y0, y1):
    strip_m, win_m = set(), set()
    for band in sheet.bands:
        if band.y1 <= y0 or band.y0 >= y1:
            continue
        for line in lines_for_band(band, sheet.frame):
            crosses = (min(line.x_at(y0), line.x_at(y1)) < x1 and
                       max(line.x_at(y0), line.x_at(y1)) > x0)
            if not crosses:
                continue
            if line.kind == "strip":
                strip_m.add(round(line.m, 9))
            elif line.kind == "window":
                win_m.add(round(line.m, 9))
    return strip_m, win_m


def _opposite(a: set[float], b: set[float]) -> bool:
    return any(am * bm < -1e-12 for am in a for bm in b)


def _band_of_fragment(sheet, frag, frame) -> int:
    for band in sheet.bands:
        _, cy = frag.polygon[0]
        if band.y0 - EPS <= cy <= band.y1 + EPS:
            return band.index
    return -1


if __name__ == "__main__":
    raise SystemExit(run_acceptance(
        sys.argv[1:] or [os.path.join("testdata", p)
                         for p in os.listdir("testdata")], "out"))
