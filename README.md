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

## 实测响应校准

换供应商后同规格柱镜名义光窗两侧漏光且左右不等。工作台底部“实测响应校准”面板用试条的亮带相位区间、已知线性反射亮度、测窗位置与实测误差，按像素内连续相位面积（跨柱接缝连续）标定工单分段透过率的可行范围，经独立留出试条保留全部满足实测的响应，并为同规格印样给出各视图线性光贡献、总透光范围、按总光归一的颜色范围与交付判定（可交付 / 无光 / 响应不唯一影响校样 / 证据冲突），同时输出观察校样、归一前净亮度图和区域确认图。

```sh
curl -s http://127.0.0.1:8080/api/lenticular-press/calibration-sample   # 内置校准工单
curl -s -X POST http://127.0.0.1:8080/api/lenticular-press/calibrate \
  -H 'Content-Type: application/json' --data @calibration-order.json
```

内置工单包含两条分别只覆盖左/右单侧的拟合亮带、一条跨柱同时照亮左翼与中窗的拟合亮带，以及只检验左翼+中窗合计与右翼的留出试条；“留一实验：去掉左侧单侧试条”按钮可复现灰图仍可确认、红蓝分两翼印样出现不可确认区域。校准不改变送印印样，实际送印图仍由原稿物理视条决定。

## 运行检查

```sh
./build/workbench -check all
```

`-check` 也接受单个工作流名（`phase`、`conservation`、`observer`、`export`、`invalid`、`calibration`、`calibration-invalid`）。检查通过生产 HTTP 入口，使用内置确定性数据。详细规则和工作流见 `PROJECT_SPEC.md`。`go test ./...` 运行校准几何与 LP 的单元/交叉验证。独立测试套件留待后续维护。
