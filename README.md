# 柱镜光栅印样台

印前人员给同一画面的多个视角和实体柱镜节距，按离散像素与连续斜柱镜相交面积编织印样，并在指定观察相位复核错视串扰。

## 在 Linux 上启动

安装 Go 1.23 或以上版本和现代浏览器。运行使用 Go 标准库和嵌入式静态资源。

```sh
mkdir -p build && CGO_ENABLED=0 go build -o build/workbench ./cmd/workbench
./build/workbench -addr 127.0.0.1:8080
```

浏览器打开 `http://127.0.0.1:8080`；并行启动多个仓库时，为每个进程指定不同的 `-addr` 端口。页面会自动打开内置样例。

载入样例或导入视图，检查交错印样，调整观察目标与偏移以核看出现的其他视图。分别下载带物理分辨率的印样、观察校样和光窗比例报告。

## 项目输入

项目 JSON 的 `views` 含 2 至 8 份视图，单项为 `name` 与 Base64 编码的 `png`。图像须同尺寸。`dpi` 是每英寸打印点数，`lpi` 为每英寸柱镜数，`slant` 为斜角，`phase` 和 `offset` 以柱镜周期表示，`observer` 为从 0 开始的观察视图。

可选的 `scratches` 描述同一印样另一张印片所装的带划痕柱镜：

- `items`：划痕列表，每项为 `polygon`（成品片材毫米坐标多边形，原点为印面左上角，x 向右、y 向下）和 `transmission`（多边形内实测透过比例，0–1）。
- `measured`：确认已测过的范围多边形列表；落在已测范围外的划痕部分为未测区。
- `range`：未测区只能给出的透光范围 `[下限, 上限]`，缺省 `[0, 1]`。

带划痕资料时，响应在 `scratch` 中额外给出装划痕柱镜后的观察校样（`proof`）、剩余光窗（`remaining`，受未测区影响的像素以橙色区分）和指标（`metrics`）：亮度损失与平均剩余光按实际漏光计、不向无遮挡归一；仍有光时各视图来源占比按剩余光归一；受未测区影响的指标给区间并以 `measured` 标记，无光时以 `voids` 标记。未装划痕的同印样结果仍在 `print`、`proof`、`metrics` 中，可直接对比。

通过 `GET /api/lenticular-press/sample` 获取内置项目 JSON。将同结构的 JSON 提交到 `POST /api/lenticular-press` 可得到工作流结果或可读错误。服务默认仅监听本机。浏览器前端使用 HTML、CSS 和原生 JavaScript 模块。

## 运行检查

```sh
./build/workbench -check all
```

`-check` 也接受单个工作流名。检查通过生产 HTTP 入口，使用内置确定性数据。详细规则和工作流见 `PROJECT_SPEC.md`。独立测试套件留待后续维护。
