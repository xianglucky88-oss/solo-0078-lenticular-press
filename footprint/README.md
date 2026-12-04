# 立体柱镜小样 · 展台脚印站位分析

给展台柱镜小样标脚印前，用工单数据求「在哪个站位线段上，左右眼对所有检验小窗都能同时看清各自源图」。
本目录是一个**纯 Python 标准库**实现的分析器、三个确定性核对件和独立核对脚本，不依赖第三方包。

- 分析引擎：`src/footprint.py`（库 + CLI）
- 核对脚本：`src/verify.py`（34 项独立核对，含稠密采样与独立参考算式）
- 单元测试：`src/test_footprint.py`（7 项）
- 三个核对件工单：`data/wo_a_far_optima.json`、`data/wo_b_barely_pass.json`、`data/wo_c_corner_leak.json`
- 生成物：`out/*.report.json`、`out/*.report.md`、`out/verify_report.txt`
- 核对件生成器（设计参数的确定性来源）：`tools/make_fixtures.py`；调参草稿在 `scratch/`

## 问题与判定规则

### 1. 几何（同一站位，两眼用各自真实观察角）

`s` 是双眼连线中点（脚印中心）沿站位线的横向坐标，与小窗横坐标 `x_w` 同轴同向；
观看距离 `D` 是站位线到展板平面的垂直距离，眼间距 `b`：

```
x_L(s) = s - b/2 ,  x_R(s) = s + b/2
θ_{e,w}(s) = atan2( x_w - x_e(s), D )      # 相对展板法线，度
```

不允许用一个中心角代替两眼——`b/D` 约 5° 的角差正是立体分离的来源。

### 2. 分段线性标定 → 透过来源

每个检验小窗 `w`（一件片材/一个分开的小窗各自一张标定表）给出按 θ 升序的节点
`(theta_deg, u_mm)`，在节点间分段线性插值得到光窗位置 `u = U_w(θ)`；标定范围外按不合格处理。
片材源图槽位响应 `T_k(u)`（各源图在光窗位置的绝对透过量，可周期延拓）给出该眼该窗的**透过来源构成**。
边角半柱切割边的漏光用 `edge_leak` 分段线性项 `L(u)` 表示，计入非目标透过。

### 3. 两个门槛（每只眼 × 每个小窗）

工单给 `min_transmittance = T_min` 与 `max_crosstalk = C_max`，该眼应看源图为 `t`：

```
T = T_t(u)                                  # 目标源图透光，要求 T >= T_min
C = ( Σ_{k≠t} T_k(u) + L(u) ) / ( Σ_k T_k(u) + L(u) )   # 串入比，要求 C <= C_max
```

站位 `s` 合格当且仅当**所有眼 × 所有小窗**的两个条件同时成立（合取，不能只看最好的窗或最好的眼）。

### 4. 求可用段，且不连接中间失败处

对每条约束定义带符号余量（T：`T−T_min`；C：`C_max−C`），用 0.2 mm 网格扫描 + 二分（1e-9 mm）
枚举全部阈值根，并对零透过死区边缘的指标跳变做伪根甄别。所有根把允许线段切成原子区间，
按区间中点的合取判定装配连续合格段；相邻合格原子区间才合并，**中间任一失败区间都不会被桥接**。
每段两端给出：边界类型（阈值交叉 / 工单线段端）、限制眼、限制小窗、指标、实测值、阈值、余量；
端点若为阈值根，该根记录就是「两端的限制眼及小窗」。

### 5. 端点位置误差 ε 与「待查」

工单给 `endpoint_error_mm = ε`（脚印端点可接受的位置误差）。对每个名义光学合格段 `[L,R]`：

- 阈值边界两侧各 ε 是**边界不确定带**：实际落点的端点误差可能把站位推过阈值，
  模型无法区分合格与未知 → 该带只报 `待查`；
- 名义段向内各缩 ε 得**保证可签脚印段** `[L+ε, R−ε]`（宽 `W−2ε`）；
- 若 `W ≤ 2ε`（内缩后为空），整段都落在误差可跨越阈值的范围内 → 该段判 `pending`，
  **只报待查、不标脚印**。

## 工单 JSON 格式（摘要）

```json
{
  "work_order_id": "WO-...",
  "title": "…",
  "viewing_distance_mm": 700,
  "eye_spacing_mm": 64,
  "standing_segment_mm": [-300, 300],
  "endpoint_error_mm": 6,
  "limits": {"min_transmittance": 0.6, "max_crosstalk": 0.3},
  "sources": [{"id": "SRC_L", "name": "左眼源图"}, {"id": "SRC_R", "name": "右眼源图"}],
  "eye_sources": {"L": "SRC_L", "R": "SRC_R"},
  "windows": [
    {
      "window_id": "W-R2", "side": "right", "x_mm": 190,
      "calibration": {"nodes": [{"theta_deg": -40, "u_mm": -4.05}, "..."]},
      "optics": {"period_mm": 2.0,
                 "profiles": {"SRC_L": [[-1, 0], [0, 0.98], [1, 0]],
                              "SRC_R": [[-1, 0.98], [0, 0], [1, 0.98]]}},
      "eye_sources": {"L": "SRC_L", "R": "SRC_R"},
      "edge_leak": {"side": "high", "u_start": -0.5, "u_edge": -0.4,
                    "max_transmission": 0.22}
    }
  ]
}
```

- `calibration.nodes` 按 `theta_deg` 升序、至少 2 点；`u_mm` 可不单调（实测标定允许反向斜率）。
- `profiles` 的点按 `u` 升序、透过量 ∈ [0,1]；给 `period_mm` 时按周期折回一个周期插值，
  否则按给定折线插值、超出端点按 0 透过处理。
- `edge_leak.side` 为 `high`（u 越大越靠近切边）或 `low`；可省略。
- `eye_sources` 可在工单级给默认值，在每个小窗内覆盖。

## 运行

```sh
# 分析单个工单（输出 JSON + 中文 Markdown 报告）
python3 -I src/footprint.py analyze data/wo_a_far_optima.json \
  --out-json out/a.json --out-md out/a.md

# 批量分析目录
python3 -I src/footprint.py batch data --outdir out

# 打印根与段的诊断 JSON
python3 -I src/footprint.py diagnose data/wo_c_corner_leak.json

# 单元测试
python3 -I src/test_footprint.py

# 三件核对（含独立稠密采样、独立参考算式、C 件无漏光反事实）
python3 -I src/verify.py
```

`-I` 为隔离模式；脚本目录会自动加入 `sys.path`，无第三方依赖。

## 三个核对件（设计意图与结论见 [RESULT.md](RESULT.md)）

| 件 | 现象设计 | 结果 |
| --- | --- | --- |
| A `wo_a_far_optima` | 左右眼最佳处隔得很远（L≈−40，R≈+156，相隔 196 mm） | 1 个 firm 段 [33.43, 73.51]；左端限右眼@W-R2 串入，右端限左眼@W-L2 串入 |
| B `wo_b_barely_pass` | 窄尖槽 + 紧门槛，两眼在一段内勉强通过（段宽 11.28 mm） | 段 [−0.85, 10.43]，宽 ≤ 2ε=16 → **整段待查**；两端分别限右眼@W-R2、左眼@W-L2 透光 T=0.70 |
| C `wo_c_corner_leak` | 右外角 W-RC 半柱切边漏光 | 有漏光段 [−28.17, 20.14]；右端限左眼@W-RC 串入（漏光 0.22）；无漏光反事实为 [−28.17, 28.17]，探针 s=+24 有漏光不合格、无漏光合格 |

核对结果：单元测试 7/7 通过；`verify.py` 34/34 项通过
（独立参考算式与引擎最大偏差 ~1e-15；稠密采样区间与根求段一一吻合）。
