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
| 诊断平直竖柱试印 | 在竖柱试条上录入定位尺与相位实测 | 全部实测被同一组缩放、柱距与初始偏移解释 | 忽略跨整圈或零接缝会误判证据冲突 | `diagnosis-joint-inference` |
| 识别整圈与跨零读数 | 远距同相、第三点跨零的试条 | 远距点补整圈、跨零点仍合格，类别唯一才给建议 | 改坏第三点后所有组合都解释不了须判证据冲突 | `diagnosis-evidence-conflict` |

## 平直竖柱试印诊断

小样贴好后越往右越对不上，多为打印横向比例与实体柱距不一致累积的拍频漂移。诊断只接受斜角为零的竖柱，诊断期间沿用原印张与校样，不重新出片。工单经 `POST /api/lenticular-press/trial-diagnosis` 提交，`GET .../trial-diagnosis/sample` 取内置确定性试条。

工单包含：定位尺各标记的横向像素坐标、相对首标记的实测毫米间距与统一毫米容差；印张内若干横向毫米位置上“柱镜相位−印纹相位”的模一实测值与各自圈容差；打印横向比例与实体柱距分别给出允许搜索范围和合格范围。名义打印周期为 `25.4/DPI·(DPI/LPI)`，实印周期等于名义周期乘实印横向比例；实体柱镜允许任意初始偏移。

设比例为 s、实体柱距为 P、初始相位差为 φ0，拍频 b = 1/P − 1/(p0·s)。定位尺用区间交叠求 s 的可行闭区间；相位测点以一柱为一圈，先按首测点在圆上切弧，再对后续测点枚举整圈数 k 做区间传播，天然允许相位误差跨零接缝、相邻测点间多走整圈。报告保留每个仍能解释全部数据的纠偏类别（均合格、调打印、换片材、两项都改）及各类一组可回算到原测点的参数（含每个测点补的整圈数、展开值与残差）。类别唯一时才给对应建议，多类别并存给“待查”，无任何组合可解释时标“证据冲突”。

## 模块与边界

`cmd/workbench` 启动进程。`internal/webkit` 负责 HTTP 协议、请求大小限制、多路由组合和检查入口。`internal/product` 负责 JSON 输入、调用领域逻辑和输出。`web/js` 负责表单、图形或播放控件和导出交互。

- `internal/diagnosis/validate.go` 提供诊断工单校验。
- `internal/diagnosis/math.go` 提供绕圈、圆弧区间、定位尺比例区间与相位可行性。
- `internal/diagnosis/search.go` 提供整数圈枚举的拍频区间与类别归类。
- `internal/diagnosis/diagnose.go` 提供 `Diagnose`、自适应矩形探查与原测点回放。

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

## 验证

`./build/workbench -check all` 通过同一服务路由执行上述样例和失败分支，包含六个诊断检查。项目使用确定性合成数据，不需要账户、数据库或远程服务。`internal/diagnosis` 另附 Go 单元测试，用 `go test ./...` 运行。独立测试套件留待后续维护。
