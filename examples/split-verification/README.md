# 大幅分幅柱镜复校核对产物

本目录由以下命令确定性生成：

```sh
go run ./cmd/splitverify -out examples/split-verification
# 或
./build/splitverify -out examples/split-verification
```

也可运行生产 HTTP 检查：

```sh
./build/workbench -check split
go test ./internal/split
```

`splitverify` 写完文件后会重新读取磁盘上的 `sheet-1.png`…`sheet-3.png`，用这些分幅文件像素再次复装并生成校样；只有与报告像素一致才返回成功，结果记录在 `verification-summary.json` 的 `disk_file_recheck`。

## 工单参数

- 整幅原图：360 × 96 像素，由红、绿、蓝三张 5×7 位图编号视图（数字 1/2/3）按柱镜工作流编织。
- 柱镜：600 DPI / 97 LPI，柱距 `6.185567010309279` 像素/柱（非整数），`phase=0`，竖直柱。
- 打印机最大送印宽：150 像素；统一接缝侧出血：7 像素。
- 纸底颜色：`#F2E8D5`。
- 候选裁缝按左至右编号：C0 x=96、C1 x=98、C2 x=100、C3 x=144、C4 x=232、C5 x=233、C6 x=238；每条公差 ±1 整数像素。
- 最优选择：候选序号 `[0, 4]`，即 x=96 与 x=232 两条裁缝，共 3 张印张。

## 必含反例/记录

1. **刚越柱边的候选 C1**：名义 x=98 位于柱 #15 `[92.783505, 98.969072)`；上公差端点 x=99 进入柱 #16，仅越过柱边 `98.969072` 约 `0.030928` 像素，因此不可选。
2. **出血使方案超宽的 C3**：正文位置 x=144 本身小于印机上限 150，但作为左幅时含 7px 出血的送印宽为 `144+7=151`，超过 150。
3. **露底实贴记录**：`sheet-3` 裁后实际偏移 `+2`。诊断为 `x=232, width=2` 的空隙，使用纸底 `#F2E8D5`；见 `assembly-gap-base.png` 与 `proof-gap-base.png`、`placement-gap.json`。
4. **压过邻张的实贴记录**：`sheet-3` 偏移 `-2`。诊断为 `x=230, width=2` 的重叠，下层 `sheet-2`、表层 `sheet-3`（工单 Z 顺序为 sheet-1 → sheet-2 → sheet-3）；见 `assembly-overlap-top.png` 与 `proof-overlap-top.png`、`placement-overlap.json`。

零偏移方案的 `assembly-nominal.png` 与 `full-woven-print.png` 像素一致；该断言同时由 `go test` 和 `./build/workbench -check split` 执行。

## 文件说明

- `source-view-1.png` … `source-view-3.png`：带颜色和编号的输入视图。
- `full-woven-print.png`：交给分幅流程的整幅柱镜编织原稿（带 600 DPI pHYs）。
- `sheet-1.png` … `sheet-3.png`：实际送印分幅文件；尺寸分别为 103、150、135 像素宽，均含接缝侧出血和 DPI 信息。
- `work-order.json`：班组复核工单，含整幅尺寸、全局柱镜坐标、候选判定、裁切局部坐标、正文相位、Z 顺序和文件名。
- `split-report-nominal.json`：包含分幅 PNG Base64 的完整 API 报告。
- `assembly-nominal.png` / `proof-nominal.png`：零偏移实物复装图与整块柱镜观察校样。
- `assembly-gap-base.png` / `proof-gap-base.png` / `placement-gap.json`：露底记录；JSON 的 `sheet_phases` 记录 sheet-3 实贴 x=234、相对柱镜相位偏移 `+0.323333` 个柱周期。
- `assembly-overlap-top.png` / `proof-overlap-top.png` / `placement-overlap.json`：重叠压盖记录；JSON 的 `sheet_phases` 记录 sheet-3 实贴 x=230、相位偏移 `-0.323333` 个柱周期。
- `verification-summary.json`：上述参数、候选判定、最优序列和边界记录的机器可读摘要。

浏览器中也可打开 `/split.html`，载入同一内置样例，在“实际水平整数偏移”中录入偏移并重新复算、下载各分幅和校样。
