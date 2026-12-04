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

通过 `GET /api/lenticular-press/sample` 获取内置项目 JSON。将同结构的 JSON 提交到 `POST /api/lenticular-press` 可得到工作流结果或可读错误。服务默认仅监听本机。浏览器前端使用 HTML、CSS 和原生 JavaScript 模块。

## 运行检查

```sh
./build/workbench -check all
```

`-check` 也接受单个工作流名。检查通过生产 HTTP 入口，使用内置确定性数据。详细规则和工作流见 `PROJECT_SPEC.md`。独立测试套件留待后续维护。

## 中间视角补全与柱镜核对

`cmd/middleview` 实现两侧原片、同标尺深度、带符号水平视差和确认像素对驱动的中间视角补全。它使用 16×16 等面积子样本处理分数边缘，按显式像素对在线性光上按比例过渡，单侧证据保留该侧颜色，无法确认的面积输出待补标记，并把补出视角送回原有物理视槽流水线。

```sh
go build -o build/middleview ./cmd/middleview
./build/middleview -check
./build/middleview -out output/middle-view
```

默认内置题目要求的立柱遮挡纹理背景核对单（含分数边缘、单侧可见表面、真实黑色和紧邻黑色的部分待补缺口），产物与 `verification_report.json` 写入 `output/middle-view/`。`./build/workbench -check all` 也包含 `middle` 验收检查。
