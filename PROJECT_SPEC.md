# 柱镜光栅印样台产品规格

准备柱镜多视图小样与观察校对的印前人员使用本工作台。印前人员给同一画面的多个视角和实体柱镜节距，按离散像素与连续斜柱镜相交面积编织印样，并在指定观察相位复核错视串扰。

## 输入和产物

项目 JSON 的 `views` 含 2 至 8 份视图，单项为 `name` 与 Base64 编码的 `png`。图像须同尺寸。`dpi` 是每英寸打印点数，`lpi` 为每英寸柱镜数，`slant` 为斜角，`phase` 和 `offset` 以柱镜周期表示，`observer` 为从 0 开始的观察视图。

可选的 `scratches` 描述同一印样另一张印片所装的带划痕柱镜：`items` 为划痕多边形（成品片材毫米坐标，原点为印面左上角，x 向右、y 向下）及多边形内实测透过比例 `transmission`；`measured` 为确认已测过的范围多边形；`range` 为未测区只能给出的透光范围，缺省 `[0,1]`。

载入样例或导入视图，检查交错印样，调整观察目标与偏移以核看出现的其他视图。分别下载带物理分辨率的印样、观察校样和光窗比例报告。带划痕资料时同时得到装划痕柱镜后的观察校样、剩余光窗和亮度损失与来源串入指标。

## 计算规则

柱镜方向与密度建立连续光栅。按每个像素与视图区相交的面积分配源视图，在 sRGB 对应的线性光值上叠加。观察校样使用指定视窗，其位置改变校样、采光率和串扰，不改打印印样。

划痕只衰减恰好落入其毫米范围的实体观察窗面积，按相交面积精确求积；观察窗看不到的视条即使在划痕下面也不影响该视角结果。重叠的划痕各自独立衰减（透过率相乘）。划痕多边形落在已测范围外的部分为未测区，只能按透光范围取两端值，受未测区影响的指标一律给区间。划痕观察校样以未遮挡光窗为分母，平均亮度体现实际漏光，不向无遮挡归一；仍有光时各视图占比按剩余光归一，无光或实测不足分别标记。

## 工作流

| 工作流 | 操作 | 成功表现 | 异常或反例 | 检查名 |
| --- | --- | --- | --- | --- |
| 建立印刷柱镜光栅 | 编辑 DPI、LPI、斜角和印样位相 | 同一实体位相循环得到同一印样 | 忽略斜角或累积取整会破坏周期 | `phase` |
| 计算像素视图占比 | 查看印样和光窗的各视图份额 | 每个像素实际相交份额守恒 | 负面积或漏算使各视图占比和不为 1 | `conservation` |
| 复核观察位相 | 切换查看视图或移动观察位相 | 光窗、观察校样及串扰变化而印样相同 | 用观察偏移重做周期会篡改打印印样 | `observer` |
| 下载带 DPI 的印样 | 点击下载印样 | 文件是可解码 PNG 且物理密度为指定 DPI | 丢失物理密度会误报印样尺寸 | `export` |
| 拒绝无有效印样的输入 | 导入多视图项目 | 尺寸、名称与实体节距一致才可生成 | 不一致的图像尺寸或无效光栅参数无法生成 | `invalid` |
| 复核划痕柱镜装配 | 导入带划痕资料的项目并对比未装划痕的同印样 | 划痕只衰减落入其范围的观察窗，重叠独立衰减，未测区给区间 | 衰减看不到的视条、把剩余光归一成无遮挡或给未测区定值都属错误 | `scratch` |

## 模块与边界

`cmd/workbench` 启动进程。`internal/webkit` 负责 HTTP 协议、请求大小限制和检查入口。`internal/product` 负责 JSON 输入、调用领域逻辑和输出。`web/js` 负责表单、图形或播放控件和导出交互。

- `internal/lens/coverage.go` 提供 `areaBefore`、`coverage`。
- `internal/lens/dpi.go` 提供 `physicalPrint`。
- `internal/lens/encode.go` 提供 `encode`。
- `internal/lens/images.go` 提供 `readImages`。
- `internal/lens/integrate.go` 提供 `integrateWindow`、`crossY`。
- `internal/lens/interlace.go` 提供 `weave`。
- `internal/lens/layout.go` 提供 `validate`。
- `internal/lens/metrics.go` 提供 `metrics`、`record`。
- `internal/lens/phase.go` 提供 `edges`、`physical`。
- `internal/lens/process.go` 提供 `Process`。
- `internal/lens/proof.go` 提供 `proofRow`、`scratchedProofRow`、`remainingRow`。
- `internal/lens/scratch.go` 提供 `validateScratches`、`prepareScratches`、`attenuate`、`windowPieces`。

## 验证

`./build/workbench -check all` 通过同一服务路由执行上述样例和失败分支。项目使用确定性合成数据，不需要账户、数据库或远程服务。独立测试套件留待后续维护。
