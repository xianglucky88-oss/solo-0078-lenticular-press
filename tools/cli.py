#!/usr/bin/env python3
"""命令行入口：处理单个工单或生成并跑完整验收。

用法：
  python3 -m tools.cli process <workorder.json> <out_dir> [--dpi N]
  python3 -m tools.cli acceptance [--data testdata] [--out out]
"""

from __future__ import annotations

import argparse
import json
import os
import sys

sys.path.insert(0, os.path.dirname(os.path.dirname(os.path.abspath(__file__))))

from sheetproof.fixtures import write_all
from sheetproof.workorder import load_workorder, process, write_outputs


def cmd_process(args) -> int:
    order = load_workorder(args.workorder)
    result, valid = process(order)
    if not valid.ok:
        first = valid.first
        print(f"拒绝：片材非法，最早缺陷 {first.kind} "
              f"截段={first.band} 柱={first.lens}：{first.detail}",
              file=sys.stderr)
        print("旧印样保留，未写出任何新产物。", file=sys.stderr)
        return 2
    dpi = args.dpi if args.dpi is not None else order.get("dpi")
    base = os.path.splitext(os.path.basename(args.workorder))[0]
    paths = write_outputs(result, args.out_dir, dpi, base)
    print(json.dumps({
        "status": "ok",
        "conservation_error": result.conservation_error(),
        "outputs": vars(paths),
    }, ensure_ascii=False, indent=2))
    return 0


def cmd_acceptance(args) -> int:
    # 延迟导入，避免 process 子命令拉测试依赖。
    sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
    from acceptance import run_acceptance
    paths = write_all(args.data)
    return run_acceptance(paths, args.out)


def main() -> int:
    parser = argparse.ArgumentParser(description="柱镜片印样/实体校样工具")
    sub = parser.add_subparsers(dest="cmd", required=True)

    p = sub.add_parser("process", help="处理一个工单 JSON")
    p.add_argument("workorder")
    p.add_argument("out_dir")
    p.add_argument("--dpi", type=float, default=None)
    p.set_defaults(func=cmd_process)

    a = sub.add_parser("acceptance", help="生成验收工单并运行全部断言")
    a.add_argument("--data", default="testdata")
    a.add_argument("--out", default="out")
    a.set_defaults(func=cmd_acceptance)

    args = parser.parse_args()
    return args.func(args)


if __name__ == "__main__":
    raise SystemExit(main())
