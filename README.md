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

## 视带排版工单

展览样片观察角密集时，`POST /api/lenticular-press/bands` 接受一柱内视带排版工单：`dpi`、`lpi`、`slant`、`phase` 为实际印刷参数；`views` 按固定视序给出各视图的 `low`/`high` 相位范围、每条测量行至少占有的全像素数 `full` 与观察窗内成品贡献下限 `contrib`；`bounds` 给出相邻视图之间边界的首选位置 `prefer` 与工单允许选择的候选 `candidates`（单候选即固定边界）；`rows` 为斜边上的测量行。`GET /api/lenticular-press/bands/sample` 获取内置工单。

结果 `ok` 为真时 `bounds` 是移动总量最小的排法（持平依输入边界次序），`rows` 给出各测量行实测；为假时保留旧样（首选边界），`conflicts` 指出导致无法排版的视带与测量行。

## 运行检查

```sh
./build/workbench -check all
```

`-check` 也接受单个工作流名。检查通过生产 HTTP 入口，使用内置确定性数据。详细规则和工作流见 `PROJECT_SPEC.md`。独立测试套件留待后续维护。
