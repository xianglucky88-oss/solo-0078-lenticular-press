# 柱镜光栅印样台产品规格

准备柱镜多视图小样与观察校对的印前人员使用本工作台。印前人员给同一画面的多个视角和实体柱镜节距，按离散像素与连续斜柱镜相交面积编织印样，并在指定观察相位复核错视串扰。

## 输入和产物

项目 JSON 的 `views` 含 2 至 8 份视图，单项为 `name` 与 Base64 编码的 `png`。图像须同尺寸。`dpi` 是每英寸打印点数，`lpi` 为每英寸柱镜数，`slant` 为斜角，`phase` 和 `offset` 以柱镜周期表示，`observer` 为从 0 开始的观察视图。

载入样例或导入视图，检查交错印样，调整观察目标与偏移以核看出现的其他视图。分别下载带物理分辨率的印样、观察校样和光窗比例报告。

## 计算规则

柱镜方向与密度建立连续光栅。按每个像素与视图区相交的面积分配源视图，在 sRGB 对应的线性光值上叠加。观察校样使用指定视窗，其位置改变校样、采光率和串扰，不改打印印样。

大幅分幅以整幅纸面左上角为原点，使用 `pitch = DPI / LPI` 的连续非整数像素柱距；竖直柱边界为 `x_k = (k - phase) * pitch`。候选裁缝位于整数裁线 `x`，装贴公差为整数像素 `t`；只有 `x-t` 与 `x+t` 都属于名义裁缝所在的同一条完整柱镜时才可选。每个内部接缝的相邻送印稿各包含 `bleed` 像素接缝侧出血，外边缘只做外裁、不添加拼缝出血。送印稿源矩形、裁切线、正文相位和柱镜相位均引用整幅原稿坐标，禁止在每张纸左缘重新起相。规划在候选序列中求最少裁缝数；同基数序列按候选左至右序号的字典序选择。

实贴复验直接解码分幅 PNG：按工单局部裁切标记取出裁后正文，按 `stack_order` 的 Z 顺序绘制到整幅画布；未覆盖区域使用 `base_color`，重叠区域保留最前表层。随后把该实物层作为印刷像素，用同一整块柱镜几何生成观察校样。

## 工作流

| 工作流 | 操作 | 成功表现 | 异常或反例 | 检查名 |
| --- | --- | --- | --- | --- |
| 建立印刷柱镜光栅 | 编辑 DPI、LPI、斜角和印样位相 | 同一实体位相循环得到同一印样 | 忽略斜角或累积取整会破坏周期 | `phase` |
| 计算像素视图占比 | 查看印样和光窗的各视图份额 | 每个像素实际相交份额守恒 | 负面积或漏算使各视图占比和不为 1 | `conservation` |
| 复核观察位相 | 切换查看视图或移动观察位相 | 光窗、观察校样及串扰变化而印样相同 | 用观察偏移重做周期会篡改打印印样 | `observer` |
| 下载带 DPI 的印样 | 点击下载印样 | 文件是可解码 PNG 且物理密度为指定 DPI | 丢失物理密度会误报印样尺寸 | `export` |
| 拒绝无有效印样的输入 | 导入多视图项目 | 尺寸、名称与实体节距一致才可生成 | 不一致的图像尺寸或无效光栅参数无法生成 | `invalid` |
| 大幅宽图分幅与实贴复校 | 打开 `/split.html` 或调用 `/api/lenticular-press/split` | 最少印张方案、公差端点留在同一柱镜、出血宽度合法；零偏移分幅像素复原整图；露底/重叠记录和柱镜校样正确 | 候选刚越柱边、出血导致 151>150、偏移产生纸底空隙或错误表层 | `split` |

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
- `internal/lens/proof.go` 提供 `proofRow`，并通过 `ObservePrint` 对已合成的分幅实物层生成整块柱镜观察校样。
- `internal/split` 提供 `BuildPlan`、`chooseSequence`、`seamCheck`、`Process`、`Assemble`、`DemoRequest` 和 `WriteDemo`，负责候选柱镜约束、最少印张选择、同源裁切、分幅 PNG、实贴层合成与确定性核对产物。
- `cmd/splitverify` 是可独立运行的分幅核对命令；`web/split.html` 与 `web/js/split.js` 提供分幅工单、候选表、分幅下载和实贴偏移复算界面。

## 验证

`./build/workbench -check all` 通过同一服务路由执行上述样例和失败分支。项目使用确定性合成数据，不需要账户、数据库或远程服务。独立测试套件留待后续维护。

`./build/workbench -check split` 通过 HTTP 入口验证分幅规划、越柱候选、出血超宽、零偏移像素复原、露底/压盖记录和校样变化；`go test ./internal/split` 覆盖最少印张与字典序平局规则。`./build/splitverify -out examples/split-verification` 生成可交付班组复核的分幅文件、工单和校样图片。
