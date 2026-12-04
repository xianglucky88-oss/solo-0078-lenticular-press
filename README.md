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

## 大幅宽图分幅与实贴复校

`/split.html` 提供大幅变图分幅台，也可直接运行：

```sh
./build/workbench -check split
go run ./cmd/splitverify -out examples/split-verification
# 或先构建：go build -o build/splitverify ./cmd/splitverify && ./build/splitverify
```

分幅接口为 `GET /api/lenticular-press/split/sample` 和 `POST /api/lenticular-press/split`。请求接收整幅原图 PNG、`max_sheet_width`、统一 `bleed`、左至右排序的整数候选裁缝 `candidates[].x/tolerance`、平直竖柱几何（`dpi/lpi/phase/views/observer`）、纸底颜色、工单前后顺序 `stack_order`，以及裁后实贴整数偏移 `placements`。

规划规则：

- 每条名义裁缝的 `x±tolerance` 必须落在同一条完整、连续、非整数像素宽度的柱镜内；工单输出柱镜编号和全局坐标区间。
- 每张送印稿从整幅原稿同一全局坐标裁切；接缝侧包含 `bleed`，外边缘不设拼缝出血；所有文件宽度不得超过印机上限。
- 在满足柱镜和宽度约束的候选序列中选择裁缝数最少（印张数最少）的一套；同数按左至右候选序号字典序取首套。
- 复验先解码各分幅 PNG 的印刷像素，按裁切标记取出裁后正文，再按 `stack_order` 覆盖合成；空隙填纸底颜色，最后用整块柱镜几何生成观察校样。零偏移复装必须逐像素等于整幅原稿；响应的 `sheet_phases` 同时给出每条印片的实贴坐标和相对整块柱镜的相位偏移（柱周期）。

确定性样例使用 `600 DPI / 97 LPI`（柱距 `6.185567...` 像素）和红、绿、蓝编号视图，自动核对：C1 公差端点 x=99 越过柱边 `98.969072...` 仅约 `0.0309` 像素；C3 正文宽 144 虽小于 150，但加 7px 出血后送印宽 151；sheet-3 偏移 `+2` 产生 x=232、宽 2px 的露底；偏移 `-2` 产生 x=230、宽 2px 的重叠，并由工单顺序中的 sheet-3 表层覆盖。产物包含三张编号源视图、整幅编织印样、三张分幅 PNG、`work-order.json`、两种实贴记录的复装图和柱镜校样、`verification-summary.json`。
