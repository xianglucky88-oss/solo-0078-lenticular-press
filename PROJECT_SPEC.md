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

## 验证

`./build/workbench -check all` 通过同一服务路由执行上述样例和失败分支。项目使用确定性合成数据，不需要账户、数据库或远程服务。独立测试套件留待后续维护。
