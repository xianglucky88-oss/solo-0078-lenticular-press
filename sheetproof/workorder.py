"""工单装配、渲染与产物落盘。

关键约束：
  * 合法性未通过时绝不写出新印样，旧产物原样保留；
  * 印样与实体校样来自同一件 Sheet 的同一批碎片；
  * 每份报告带面积守恒误差与逐像素误差，证明无漏算、无重复算。
"""

from __future__ import annotations

import csv
import io
import json
import os
from dataclasses import asdict, dataclass

from .color import composite, grayscale
from .engine import RenderResult, render
from .png import encode_png
from .sheet import Frame, build_sheet
from .validation import Section, validate_workorder


@dataclass
class OutputPaths:
    print_png: str
    proof_png: str
    aperture_png: str
    print_csv: str
    proof_csv: str
    report_json: str


def load_workorder(path: str) -> dict:
    with open(path, "r", encoding="utf-8") as fh:
        return json.load(fh)


def parse_sheet(order: dict):
    field_errs = validate_workorder(order)
    if field_errs:
        raise ValueError("工单字段错误：" + "；".join(field_errs))
    sections = [Section(float(s["y"]), [float(e) for e in s["edges"]])
                for s in order["sections"]]
    fr = order["frame"]
    frame = Frame(float(fr["x0"]), float(fr["x1"]),
                  float(fr["y0"]), float(fr["y1"]))
    views = int(order["views"])
    window_phase = order.get("window_phase")
    if window_phase is not None:
        window_phase = [[float(v) for v in row] for row in window_phase]
    sheet = build_sheet(sections, frame, views, window_phase)
    return sheet, frame, views


def process(order: dict) -> tuple[RenderResult, object]:
    sheet, frame, views = parse_sheet(order)
    if not sheet.valid.ok:
        # 调用方负责保留旧印样；这里不产生任何新产物。
        return None, sheet.valid
    width = int(order["pixels"]["width"])
    height = int(order["pixels"]["height"])
    result = render(sheet, width, height)
    return result, sheet.valid


def write_outputs(result: RenderResult, out_dir: str,
                  dpi: float | None, basename: str) -> OutputPaths:
    os.makedirs(out_dir, exist_ok=True)
    paths = OutputPaths(
        print_png=os.path.join(out_dir, f"{basename}_print.png"),
        proof_png=os.path.join(out_dir, f"{basename}_proof.png"),
        aperture_png=os.path.join(out_dir, f"{basename}_aperture.png"),
        print_csv=os.path.join(out_dir, f"{basename}_print_areas.csv"),
        proof_csv=os.path.join(out_dir, f"{basename}_proof_weights.csv"),
        report_json=os.path.join(out_dir, f"{basename}_report.json"))

    print_img, proof_img, aperture_img = [], [], []
    print_rows, proof_rows = [], []
    sx = (result.frame.x1 - result.frame.x0) / result.width
    sy = (result.frame.y1 - result.frame.y0) / result.height
    worst_pixel = 0.0
    for py, row in enumerate(result.ledgers):
        pr, pf, pa = [], [], []
        for px, ledger in enumerate(row):
            pw = ledger.print_share(result.views)
            pr.append(composite(pw, px, py))
            mix = ledger.proof_mix(result.views)
            pf.append(composite(mix, px, py))
            win = ledger.window_weights(result.views)
            pa.append(grayscale(sum(win)))
            worst_pixel = max(worst_pixel,
                              result.pixel_error(px, py, sx, sy))
            print_rows.append([px, py, f"{ledger.area:.12g}"] +
                              [f"{w:.12g}" for w in pw])
            proof_rows.append([px, py] +
                              [f"{w:.12g}" for w in win] +
                              [f"{w:.12g}" for w in mix])
        print_img.append(pr)
        proof_img.append(pf)
        aperture_img.append(pa)

    with open(paths.print_png, "wb") as fh:
        fh.write(encode_png(print_img, dpi))
    with open(paths.proof_png, "wb") as fh:
        fh.write(encode_png(proof_img, dpi))
    with open(paths.aperture_png, "wb") as fh:
        fh.write(encode_png(aperture_img, dpi))

    header_p = ["px", "py", "area"] + [f"view_{i}" for i in range(result.views)]
    with open(paths.print_csv, "w", newline="", encoding="utf-8") as fh:
        w = csv.writer(fh)
        w.writerow(header_p)
        w.writerows(print_rows)
    header_w = (["px", "py"] +
                [f"window_{i}" for i in range(result.views)] +
                [f"proof_{i}" for i in range(result.views)])
    with open(paths.proof_csv, "w", newline="", encoding="utf-8") as fh:
        w = csv.writer(fh)
        w.writerow(header_w)
        w.writerows(proof_rows)

    report = {
        "width": result.width,
        "height": result.height,
        "views": result.views,
        "frame": asdict(result.frame),
        "total_area": result.total_area,
        "frame_area": result.frame_area(),
        "conservation_error": result.conservation_error(),
        "worst_pixel_relative_error": worst_pixel,
        "print_totals": result.print_totals,
        "window_totals": result.window_totals,
        "proof_totals": result.proof_totals,
        "print_view_share": _normalize(result.print_totals),
        "proof_view_share": _normalize(result.proof_totals),
        "mean_aperture": sum(result.window_totals) / result.frame_area(),
    }
    with open(paths.report_json, "w", encoding="utf-8") as fh:
        json.dump(report, fh, ensure_ascii=False, indent=2)
    return paths


def _normalize(values: list[float]) -> list[float]:
    total = sum(values)
    return [v / total for v in values] if total > 0 else [0.0] * len(values)
