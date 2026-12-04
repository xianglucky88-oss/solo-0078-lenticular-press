# 柱镜变图中间视角补全与核对产物

本目录是按工单规则实现的中间视角补全结果。当前 `/workspace` 中没有额外挂载真实工单的
左右原片、深度/视差数组或像素对文件，因此程序内置了题目最后要求的确定性核对工单：
立柱遮挡有纹理背景，并在同一簇内包含分数面积边缘、单侧可见表面、真实黑色和紧邻黑色的
部分像素待补缺口。该工单已写入 `workorder.json`，可用同一命令重新载入并复现全部图像。

## 运行

仓库使用 Go 1.23 标准库和现有 `internal/lens` 物理柱镜流水线：

```sh
go build -o build/middleview ./cmd/middleview
./build/middleview -check
./build/middleview -out output/middle-view
# 对真实工单：
./build/middleview -workorder /path/to/workorder.json -out output/middle-view
```

`workorder.json` 的关键字段为：

- `width/height`、`ratio`：中间视角在左→右端点之间的比例；本核对单为 `240×160`、`0.5`。
- `left_png/right_png`：同尺寸两侧原片（JSON 中为 Base64 PNG）。
- `depth_left/depth_right`：同一距离标尺，数值越小越近。
- `disparity_left`：左像素指向右对应点的带符号水平位移；`disparity_right` 反向。
- `valid_left/valid_right`、`surface_left/surface_right`：深度/视差可确认性和表面编号。
- `pairs`：明确确认的同表面像素对；本核对单有 37,032 对。
- `lens`：原有物理视槽参数 `600 DPI、100 LPI、斜角 7°、phase=0.12、observer=1`。

## 补全规则的实现

`internal/middle/synthesize.go` 对每个输出像素使用 `16×16=256` 个等面积子样本：

1. 左端点像素块按 `M = L + ratio × disparity_left` 平移；右端点像素块按
   `M = R + (1-ratio) × disparity_right` 平移。像素内部视差和深度保持常数。
2. 每一侧先做深度 z-buffer；重叠处只保留最近表面，前景不会与背景混色。
3. 同一子样本上的左右候选若属于同一显式像素对，则在 sRGB 对应的线性光值上按
   `ratio` 过渡，再编码回 sRGB。
4. 只有一侧能证实最前表面时，直接保留该侧颜色，不与另一侧未知/遮挡颜色混合。
5. 没有可确认表面或同深度但无共同像素对时，记为 `pending_gap`，使用专用品红标记和
   高分辨率黄/品红斜纹校样，绝不由黑色背景顶替。
6. 每个原像素的四类面积分数之和严格为 1；本数据最大守恒误差为 `0`。
7. 补出的中间图作为中间视图送回原有 `internal/lens.Process`，使用同一物理视槽、
   斜角、相位和 DPI 生成带 `pHYs=23622 pixels/m`（600 DPI）的印样和工作台观察校样。

## 题目要求的关键像素

坐标为 PNG 像素索引，像素方块为 `[x,x+1) × [y,y+1)`。

| 核对点 | 坐标 | 面积/类别结果 | 像素或颜色核对 |
| --- | --- | --- | --- |
| 立柱与背景同一边缘像素 | `(96,80)` | 50% 两侧确认立柱；50% 仅左侧可证实的纹理背景 | `(134,97,142)`，与线性面积混合公式逐字节一致 |
| 单侧可见表面 | `(97,44)` | 100% 仅左侧板面 | 保留左原片 `(94,44)=(244,178,48)` |
| 紧邻真实黑色的部分缺口 | `(115,80)` | 50% 真实黑色 `(0,0,0)`；50% 待补 | 标记混合后 `(188,0,188)`，明显不是黑色 |
| 完整待补缺口 | `(120,80)` | 100% pending | `(255,0,255)` |
| 缺口另一分数边缘 | `(127,80)` | 50% pending；50% 两侧确认背景 | `(194,66,200)`，待补标记仍可见 |

几何上，立柱在中间视角的右边界为 `x=96.5`；黑色块在中间视角覆盖
`x=103.5..115.5`，待补区覆盖 `x=115.5..127.5`。因此 `(115,80)` 同一个像素内同时
包含真实黑色和待补面积；`observation_proof_subpixel.png` 在 16 倍子像素分辨率中
直接显示黑色区域与斜纹缺口的分界。

## 产物说明

- `middle_view.png`：补出的中间视角；品红/紫调表示待补面积按面积参与标记。
- `pending_coverage_mask.png`：每像素待补面积比例（白色越多缺口越大）。
- `coverage_map.png`：类别面积图：绿=两侧确认，蓝=仅左，橙=仅右，品红=待补。
- `coverage.json`：全部 38,400 个像素的面积分数和表面面积。
- `observation_proof_subpixel.png`：`3840×2560` 子像素审计校样，缺口为黄/品红斜纹。
- `observation_proof_cluster_16x.png`：关键簇的 16 倍子像素校样裁切。
- `middle_cluster.png`：关键簇原分辨率裁切。
- `lenticular_print.png`：沿用原物理视槽的三视交错印样，带 600 DPI `pHYs`。
- `lenticular_print_cluster.png`：印样关键簇裁切。
- `lenticular_print_subpixel_audit.png`：按同一斜柱镜坐标做的 16 倍视槽级审计；每个子样本按落入的视槽选择该处源色，可直接看到视槽只占像素一部分时的槽内颜色。
- `lenticular_print_subpixel_cluster_16x.png`：该视槽审计的关键簇裁切。
- `observation_proof_workbench.png`：现有工作台按 observer=1 生成的实体观察校样。
- `observation_proof_workbench_cluster.png`：该校样关键簇放大。
- `lens_aperture.png`：观察光窗。
- `lens_metrics.json`：视槽份额、光窗和串扰指标；打印份额和约为 `1/3`。
- `verification_report.json`：20 项断言及五个探针的完整结果；`pass=true`。
- `verification_contact_sheet.png`：六面板核对总览。
- `workorder.json`：可重载的确定性输入工单。

## 自动化验证

```sh
go test ./internal/middle
./build/middleview -check
./build/workbench -check all
```

当前结果：`internal/middle` 测试通过；middle 验收 20/20 通过；
`./build/workbench -check all` 依次通过 `conservation/export/invalid/middle/observer/phase`
六项检查，其中 `middle` 即本任务的立柱、边缘面积、单侧表面、黑/缺口区分断言。
