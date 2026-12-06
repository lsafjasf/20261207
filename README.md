# 图表截图读数与结论服务（ChartRead）

把图表截图转成结论时，**数据、坐标、视觉估算三层严格分离**：源数据（Data）只存在于本地 mock
规格中并仅用于核对；像素几何（Coordinate：轴范围、刻度、图例、柱体/点位）由标准库图像管线从
PNG 中提取；数值（Estimate）永远是坐标映射后的视觉估算，带粒度、区间与置信度。Go 1.24
（仅标准库，零第三方依赖）实现本地 HTTP 服务与 CLI，内置 mock 真实绘制柱状图与折线图截图，
并覆盖低分辨率刻度、坐标轴被裁、点位遮挡、截图换版等失败/版本场景。

## 需求与实现对照

| 任务要点 | 实现位置 | 行为与证据 |
| --- | --- | --- |
| 区分数据 / 坐标 / 视觉估算 | `internal/chart/model.go`、`internal/read/report.go`、`internal/conclude/conclude.go` | 每条 `Reading` 同时含 `layer="visual_estimate"`、`coordinate/point`（像素）与 `estimate`（值+粒度+区间）；mock 源数据只进入 `AccuracyCheck` 核对，不参与读数生成 |
| Go 1.24 标准库服务 | `go.mod`（`go 1.24`，无 `require`）、`main.go`、`internal/httpapi` | 仅用 `net/http`（Go 1.22+ 方法路由与 `PathValue`）、`image/png`、`image/draw`、`crypto/sha256`、`encoding/json`；自带 5×7 点阵字体也是纯 `image` 绘制 |
| 提取轴范围 | `internal/extract/axes.go` | 暗像素行列投影定位轴线→聚类刻度线→共享字形表 OCR 刻度标签→最小二乘拟合 `value=slope*pixel+intercept`，输出 `min/max/tick_step/px_per_tick/px_per_unit/linear_residual` |
| 提取图例 | `internal/extract/hits.go` `detectLegend` | 顶部条带高饱和色块列投影得色块矩形与平均色，文字条带按“下一色块左界”截断后 OCR，输出 `name/color_hex/swatch_rect/text_confidence` |
| 提取点位 | `internal/extract/hits.go` `detectBarHits` / `detectPointHits` | 按图例颜色容差分割：柱体用列投影+包围盒+基线校验；折线点在类目刻度窗口内取标记中心列带跨度中点 |
| 失败详情 + 读数置信度 | `internal/chart/model.go`（`Failure`、`Confidence`）、`internal/read/confidence.go` | 每个失败含稳定 `code/stage/message/detail/reading_id`；置信度为 `level(high/medium/low/blocked)+score+可解释 factors`，CLI、JSON、HTTP 全部输出 |
| 人工校准按版本存 JSON | `internal/service/service.go` `SubmitAxisCalibration`、`CorrectReading`；`data/calibrations.json` | 轴校准用人工 `(像素,数值)` 点拟合，残差 >2 单位判 `rejected` 并留失败详情；读数修正记录 `original/corrected/reason/operator`；记录严格绑定 `version_id` |
| 原图区域按版本存 JSON | `internal/extract/extract.go` `buildRegions`、`internal/store/versions.go` `SaveRegions`；`data/regions.json` | 每个区域含 `version_id/kind/rect/label/color/detected_by/confidence`（plot_area、axis、tick_y/x、legend_swatch、bar、line_point）；原始 PNG 存 `artifacts/screenshots/<mock>.png` |
| 解释文本按版本存 JSON | `internal/conclude/conclude.go`、`internal/service/service.go` `CreateInterpretation`；`data/interpretations.json` | 结论含中文文本与结构化 `claims`（值/小数位/`precise`/置信度/来源），按 `version_id` 绑定，重复生成修订 `revision` |
| 低分辨率刻度不得生成精确数值 | `internal/read/policy.go` `AssessResolution` | `px_per_unit<2` 或相邻刻度像素 `<18` 判低分辨率：报告粒度强制为刻度步长（如 20）、`decimals=0`、`quantized=true`、状态 `quantized_low_res`、置信度封顶 `low≤0.42`；结论文本明示“非精确值”且无小数数字 |
| 截图换版后旧结论失效 | `internal/service/service.go` `ReplaceChart`、`internal/store/records.go` `InvalidateInterpretationsByVersions` | 新截图版本登记后，旧版本置 `superseded`、其人工校准置 `stale`、**仅绑定旧版本**的结论置 `stale`（带原因与时间）；在旧版本上写结论返回 `409 ConflictError` |
| 本地 mock 承载柱状与折线图 | `internal/mock/spec.go`、`render.go`、`mock.go` | 7 个确定性规格：高清/换版/低清柱状、高清/低清折线、遮挡柱状、坐标轴裁剪；用标准库真实编码 PNG 并计算 sha256 |
| 坐标读取失败不得输出精确数值 | `internal/read/report.go` `buildReading` | 轴映射不可用或点位未检出时 `Estimate=nil`、状态 `blocked`、置信度 `blocked/0` 并附失败码；失败截图 8 槽位全阻断，遮挡图仅 Q3 REVENUE 单点阻断；失败结论 `kind=failure` 且 `claims=[]` |
| JSON 版本化持久化与重启重载 | `internal/store/store.go` | 5 个 JSON 聚合文件，临时文件 + `rename` 原子写，`New(dir)` 重载；`workflow` 演练含全新 Store 重载断言 |
| 完整演练与不变量断言 | `internal/workflow/`、`main.go demo` | `go run . demo` 跑 10 个剧情阶段、**65 项断言**，全部通过退出码 0，否则 1；`internal/workflow/demo_test.go` 在临时目录复跑 |
| 自动化测试 | `internal/*/*_test.go` | `go test ./...` 覆盖字体 OCR 闭环、提取、读数策略、存储、服务流程、HTTP；`go test -race` 通过 |

## 快速开始

```bash
# 要求 Go 1.24+（本机已验证 /home/hj/go124/go/bin/go version => go1.24.4；Go 1.27 亦可）
go mod verify
go test ./...            # 全部单元/流程/HTTP 测试
go run . demo            # 完整剧情 + 65 项断言，写 data/*.json 与 artifacts/chart-read-report.json
go run . serve -addr :8080   # 启动 HTTP 服务（启动时自动播种完整剧情）
go run . analyze -mock bar-high   # 单个图表的完整读数 JSON
make test / make demo / make serve
```

生成产物：

- `data/versions.json`：截图版本（ID、逻辑图表、sha256、尺寸、图片路径、`active/superseded`）
- `data/regions.json`：按版本保存的原图区域
- `data/calibrations.json`：人工轴校准与读数修正
- `data/interpretations.json`：按版本保存的解释文本与结构化主张（`valid/stale`）
- `data/reports.json`：完整分析报告（轴、图例、读数、置信度、失败详情、区域）
- `artifacts/chart-read-report.json`：演练总报告（断言、核对误差、全部产物快照）
- `artifacts/screenshots/*.png`：mock 生成的 7 张原始截图

## HTTP 接口

`go run . serve` 后（默认 `:8080`，可用 `-addr` 改端口；注意避开本机已占用端口）：

| 方法与路径 | 说明 |
| --- | --- |
| `GET /api/health` | 健康检查 |
| `GET /api/charts` | 本地 mock 图表清单（含类目、刻度、系列色与源数据） |
| `POST /api/charts/{mockID}/analyze` | 登记并分析 mock 图表，返回 `{version, report}` |
| `POST /api/versions/register` | 仅登记 `{"mock_id":"bar-high"}` 截图版本 |
| `POST /api/versions/{id}/analyze` | 分析已登记版本（会应用该版本生效校准/修正） |
| `POST /api/charts/{chartID}/replace` | 换版：`{"mock_id":"bar-v2"}`，旧版本失效并返回 `invalidated`/`calibrations_stale` |
| `POST /api/calibrations` | 人工轴校准 `{version_id,axis:"y",operator,reason,points:[{pixel,value}]}`；不共线返回 422 与失败详情 |
| `POST /api/readings/correct` | 人工修正读数 `{version_id,reading_id,value,operator,reason}` 并重算 |
| `POST /api/interpretations` | 生成/保存解释文本 `{version_id,author,text?}`；旧版本返回 409 |
| `GET /api/interpretations?chart_id=` | 全部解释（含 `stale` 旧结论） |
| `GET /api/conclusions?chart_id=` | 仅当前 `valid` 结论 |
| `GET /api/reports` / `GET /api/reports/{id}` | 分析报告 |
| `GET /api/regions?version_id=` | 原图区域（不带参数返回全部） |

示例：

```bash
curl -s -X POST localhost:8080/api/charts/bar-high/analyze | jq '.report.summary'
curl -s -X POST localhost:8080/api/calibrations -H 'Content-Type: application/json' -d '{
  "version_id":"cv-bar-quarterly-v1","operator":"lin","reason":"核对端点",
  "points":[{"pixel":542,"value":0},{"pixel":86,"value":100}]}'
curl -s -X POST localhost:8080/api/charts/bar-quarterly/replace \
  -H 'Content-Type: application/json' -d '{"mock_id":"bar-v2"}'
curl -s "localhost:8080/api/conclusions?chart_id=bar-quarterly" | jq '.conclusions[].status'
```

## 读数输出长什么样

高清读数（坐标层 + 估算层 + 置信度分离）：

```json
{
  "id": "rd-cv-bar-quarterly-v1-revenue-q1",
  "series": "REVENUE", "category": "Q1", "layer": "visual_estimate",
  "coordinate": {"x": 142, "y": 259, "x2": 209, "y2": 543},
  "estimate": {"raw_value": 62.05, "value": 62.1, "quantum": 0.1, "decimals": 1,
               "interval_low": 61.7, "interval_high": 62.4, "quantized": false,
               "provenance": "pixel"},
  "confidence": {"level": "high", "score": 0.96, "factors": [ {"code":"axis_ticks", "impact":0.15} ]},
  "status": "ok", "failures": []
}
```

低分辨率读数（强制刻度量化，不输出小数精确值）：

```json
{ "id": "rd-cv-bar-low-res-v1-revenue-q1", "status": "quantized_low_res",
  "estimate": {"raw_value": 62.54, "value": 60, "quantum": 20, "decimals": 0,
               "interval_low": 50, "interval_high": 70, "quantized": true},
  "confidence": {"level": "low", "score": 0.42} }
```

坐标失败读数（**没有 `estimate` 字段**，只有失败详情）：

```json
{ "id": "rd-cv-bar-broken-v1-revenue-q1", "status": "blocked",
  "confidence": {"level": "blocked", "score": 0},
  "failures": [{"code":"axis_coordinate_unavailable","stage":"read",
                "message":"轴坐标读取失败，无法把像素位置换算为数值，按规则不输出精确读数"}] }
```

## 失败码与置信度规则

- 提取阶段：`axis_y_not_found`、`axis_x_not_found`、`axis_y_ticks_missing`、`axis_x_ticks_missing`、
  `axis_y_mapping_failed`、`tick_y_label_decode_failed`、`tick_x_label_decode_failed`、
  `legend_not_found`、`legend_label_decode_failed`。
- 读数阶段：`axis_coordinate_unavailable`（轴映射不可用 → 全槽位阻断）、
  `point_coordinate_not_found`（单柱/单点缺失或被遮挡 → 仅该槽位阻断）。
- 校准阶段：`calibration_points_non_collinear`（残差 > 2 单位 → `rejected`，回退 OCR 映射）。
- 置信度分数综合：刻度数量、标签 OCR 均值、拟合线性残差、像素密度/分辨率等级、
  颜色分量质量、是否使用人工校准；分档阈值 `high≥0.80`、`medium≥0.55`、其余 `low`；
  低分辨率强制 `low` 且分数封顶 0.42；阻断为 `blocked/0`。
- 分辨率判定：`px_per_unit < 2.0` 或相邻刻度像素间距 `< 18` 即低分辨率，
  报告粒度取刻度步长（`AssessResolution`，阈值集中在 `internal/read/policy.go`）。

## 本地 mock 剧情

| mock ID | 图表 | 注入场景 | 演练断言要点 |
| --- | --- | --- | --- |
| `bar-high` | 960×600 高清分组柱状（REVENUE/COST × Q1–Q4，刻度 0–100/20） | 基线 | 轴范围/OCR/图例全对，8 读数高置信，对照真值误差 ≤1.0 |
| `line-high` | 960×600 高清折线（ALPHA/BETA × M1–M6，带标记） | 基线 | 12 点位坐标齐备，误差 ≤1.0 |
| `bar-low` | 300×190 低清柱状 | 低分辨率刻度 | 8 读数全部按步长 20 量化、`low≤0.42`、值为 20 整数倍、结论文本无小数 |
| `line-low` | 320×200 低清折线 | 低分辨率点位 | 12 读数量化降级，坐标仍可定位 |
| `bar-occluded` | 高清柱状，Q3 REVENUE 被灰层遮挡 | 单点坐标失败 | 恰 1 条 `point_coordinate_not_found` 阻断且无数值，其余 7 条高置信，结论含失败说明且无该点主张 |
| `bar-broken` | 480×320 裁掉坐标轴的导出图 | 轴读取失败 | `axis_y/x_not_found` 详情，8 槽位全 blocked、`estimate=null`，结论 `failure` 且 `claims=[]`、无小数 |
| `bar-v2` | 1000×640 换版柱状（新布局/新数据/右置图例，sha 不同） | 截图换版 | v1 `superseded`、c1 结论 `stale`、旧校准 `stale`、旧版本写结论 409；v2 8 读数高置信且误差 ≤1.0；当前结论切换 |

`go run . demo` 依次执行：高清柱状基线 → 人工校准（含被拒坏校准）→ 人工修正 → v1 结论 →
高清折线 → 低清柱状 → 低清折线 → 失败截图 → 遮挡 → 换版失效 → 全新 Store 重载与幂等换版，
共 65 项断言；`artifacts/chart-read-report.json` 留存全部检查与核对数据。

## 目录结构

```
main.go                         CLI：demo / serve / analyze
go.mod                          module github.com/lsafjasf/20261207，go 1.24，零依赖
internal/chart/                 领域模型：版本/区域/轴/图例/读数/报告/校准/结论/失败/置信度
internal/font/                  5×7 点阵字体、PNG 绘制与同表模板 OCR（含往返测试）
internal/mock/                  7 个图表规格、确定性 PNG 渲染、PNG 编码与 sha256
internal/vision/                PNG 解码/RGBA 转换/颜色距离/平均色/Hex
internal/extract/               轴与刻度提取、OCR、图例、柱体/点位几何、区域构建
internal/read/                  分辨率策略、置信度评分、槽位关联、报告组装（阻断/量化纪律）
internal/conclude/              中文解释文本与结构化 claims 生成
internal/store/                 5 个版本化 JSON 文件的原子写与重载
internal/service/               应用编排：登记/分析/校准/修正/结论/换版失效
internal/httpapi/               net/http JSON 接口与错误码映射
internal/workflow/              65 项断言的端到端剧情与产物汇总
data/                           运行后生成的版本化 JSON 状态
artifacts/                      演练总报告与 screenshots/*.png
```

## 测试与验证

```bash
go vet ./...
go test -count=1 ./...
go test -race -count=1 ./internal/store/... ./internal/httpapi/... ./internal/workflow/...
```

测试覆盖：字体 OCR 全标签往返、7 个 mock 的提取几何与失败码、低分辨率量化与阻断纪律、
存储原子持久化/重载/按版本失效、服务全流程与 409、HTTP 端点、以及在临时目录复跑的
65 项剧情断言。所有数值阈值集中在 `internal/read/policy.go` 与 `internal/service/service.go`。

## 设计边界

- OCR 针对本服务 mock 的共享点阵字体做确定性模板匹配；真实截图应替换为通用 OCR/视觉模型，
  但三层分离、置信度、失败阻断与版本失效的纪律不变。
- mock 的源数据（GroundTruth）仅用于演示与 `AccuracyCheck` 核对；真实使用时没有 Data 层，
  结论只能来自 Coordinate→Estimate，并按置信度与粒度措辞。
- 服务默认面向本地单机使用，JSON 文件即数据库；未引入第三方依赖以严格满足 Go 1.24 标准库要求。
