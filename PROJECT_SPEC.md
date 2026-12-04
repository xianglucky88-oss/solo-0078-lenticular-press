# 柱镜光栅印样台产品规格

准备柱镜多视图小样与观察校对的印前人员使用本工作台。印前人员给同一画面的多个视角和实体柱镜节距，按离散像素与连续斜柱镜相交面积编织印样，并在指定观察相位复核错视串扰。

## 输入和产物

项目 JSON 的 `views` 含 2 至 8 份视图，单项为 `name` 与 Base64 编码的 `png`。图像须同尺寸。`dpi` 是每英寸打印点数，`lpi` 为每英寸柱镜数，`slant` 为斜角，`phase` 和 `offset` 以柱镜周期表示，`observer` 为从 0 开始的观察视图。

载入样例或导入视图，检查交错印样，调整观察目标与偏移以核看出现的其他视图。分别下载带物理分辨率的印样、观察校样和光窗比例报告。

## 计算规则

柱镜方向与密度建立连续光栅。按每个像素与视图区相交的面积分配源视图，在 sRGB 对应的线性光值上叠加。观察校样使用指定视窗，其位置改变校样、采光率和串扰，不改打印印样。

## 工作流

| 工作流 | 操作 | 成功表现 | 异常或反例 | 检查名 |
| --- | --- | --- | --- | --- |
| 建立印刷柱镜光栅 | 编辑 DPI、LPI、斜角和印样位相 | 同一实体位相循环得到同一印样 | 忽略斜角或累积取整会破坏周期 | `phase` |
| 计算像素视图占比 | 查看印样和光窗的各视图份额 | 每个像素实际相交份额守恒 | 负面积或漏算使各视图占比和不为 1 | `conservation` |
| 复核观察位相 | 切换查看视图或移动观察位相 | 光窗、观察校样及串扰变化而印样相同 | 用观察偏移重做周期会篡改打印印样 | `observer` |
| 下载带 DPI 的印样 | 点击下载印样 | 文件是可解码 PNG 且物理密度为指定 DPI | 丢失物理密度会误报印样尺寸 | `export` |
| 拒绝无有效印样的输入 | 导入多视图项目 | 尺寸、名称与实体节距一致才可生成 | 不一致的图像尺寸或无效光栅参数无法生成 | `invalid` |
| 实测响应校准 | 载入校准工单样例、运行分析、做去掉左侧试条的留一实验 | 四条规定试条的连续坐标面积系数精确；完整工单交付确定颜色校样；去掉左侧试条后灰图仍可确认而红蓝两翼出现不可确认区域；冲突与无光分别反馈 | 把跨缝亮带/测窗按像素取整或把同像素两部分当重合；留出证据被忽略；响应不确定仍交付 | `calibration` |

## 实测响应校准规则

换供应商后同规格柱镜的分段透过率未知。工单给出覆盖一个柱周期的连续相位分段 `segments`（可相对名义观察位取任意原点，分段首尾相接、总跨度为 1 周期），每段单位面积透过率 `τ_k∈[0,1]`。

- 每条实测给出亮带的未取模连续相位区间（可跨柱接缝 `q∈Z`）、亮带已知线性反射亮度 `L`、测窗像素矩形与实测线性亮度 `m` 及误差半宽 `e`。预测亮度为 `L·Σ_k a_{r,k}τ_k`，其中 `a_{r,k}` 是测窗内每个像素按其像素内相位面积对“亮带∩分段周期拷贝”的积分平均（`internal/calib/geometry.go`，与 `lens.coverage` 同一 CDF 约定）。
- 拟合试条建立区间线性约束 `m−e ≤ L·a·τ ≤ m+e` 加盒约束；两阶段单纯形（`internal/calib/lp.go`，经暴力顶点枚举交叉验证）求各 `τ_k` 可行范围。独立留出试条加入后求保留可行集；无解即 `conflict` 并定位矛盾实测。
- 对另一张同规格印样，用原稿物理视条分区与校准分段在同一连续坐标上的联合面积 `g[i][k]` 计算各视图贡献的线性光；线性量用 LP 求范围，归一颜色 `(R,G,B)/(R+G+B)` 的范围用 Charnes–Cooper 分式规划求精确极值。逐像素颜色极差超过工单公差的区域在确认图中标为不可确认；全部保留响应下总光下限为零判 `no_light`，颜色超差判 `ambiguous`，全部通过才 `deliverable` 并输出代表响应的观察校样、归一前净亮度图与区域确认图。
- 校准只读原稿视图与片材坐标，不调用 `lens.weave` 改写出图；实际送印 PNG 仍由原稿物理视条决定，校准产物只服务观察校样与报告。
- HTTP：`GET /api/lenticular-press/calibration-sample` 返回内置确定性工单；`POST /api/lenticular-press/calibrate` 提交工单返回 `calib.Report`。工作台“实测响应校准”面板消费同一接口。

## 模块与边界

`cmd/workbench` 启动进程。`internal/webkit` 负责 HTTP 协议、请求大小限制和检查入口。`internal/product` 负责 JSON 输入、调用领域逻辑和输出。`web/js` 负责表单、图形或播放控件和导出交互。

- `internal/lens/coverage.go` 提供 `areaBefore`、`coverage`。
- `internal/lens/dpi.go` 提供 `physicalPrint`。
- `internal/lens/encode.go` 提供 `encode`。
- `internal/lens/images.go` 提供 `readImages`。
- `internal/lens/interlace.go` 提供 `weave`。
- `internal/lens/layout.go` 提供 `validate`。
- `internal/lens/metrics.go` 提供 `metrics`、`record`。
- `internal/lens/phase.go` 提供 `edges`、`physical`。
- `internal/lens/process.go` 提供 `Process`。
- `internal/lens/proof.go` 提供 `proofRow`。
- `internal/calib/geometry.go` 提供分段/联合面积系数（`SegmentCoefficients`、`JointViewSegment`）。
- `internal/calib/lp.go` 提供两阶段单纯形、线性与分式线性可行范围。
- `internal/calib/analyze.go` 提供 `Analyze` 约束求解、留出核对与印样颜色传播。
- `internal/calib/sample.go` 提供题目规定的确定性试条工单与留一/冲突/无光变体。
- `internal/product/calibration.go` 提供校准 HTTP 入口与 `calibration`、`calibration-invalid` 检查。
- `web/js/calibration.js` 与 `web/css/calibration.css` 提供工作台校准面板。

## 验证

`./build/workbench -check all` 通过同一服务路由执行上述样例和失败分支，包含 `calibration`（四条规定试条的面积系数、完整交付、去左条留一、冲突、无光）与 `calibration-invalid`。`go test ./internal/calib/...` 用随机多面体暴力顶点枚举核对单纯形，并用精确系数与 `lens.coverage` 交叉核对几何。项目使用确定性合成数据，不需要账户、数据库或远程服务。独立测试套件留待后续维护。
