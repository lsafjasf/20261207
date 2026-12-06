# tracechain · 分布式调用链时间线重建（Go 1.24 标准库）

`tracechain` 是一个只用 Go 1.24 标准库实现的分布式调用链摘要服务/命令行工具。它读取本地乱序 mock 链路数据，按 **Trace → Span → 重试链** 重建时间线，输出可回放的查询文本与 JSON 归档。

核心立场：**并发区间不等于因果调用**。所有调用边只来自显式标识链接（`parentSpanId` / `retryOf`）；时间重叠只标记为并发区间，时间邻近只作为观测；缺失 Span 一律标注 `uncertain`，绝不按时间邻近推断调用。

## 任务约束到实现的映射

- 避免把并发父子/兄弟关系误写成因果：`edges` 只由显式字段生成；`concurrencyIntervals`、`overlapObservations`、`proximityObservations`、`crossTraceObservations` 与 `edges` 完全分离，并带 `causality`/`pairRole`/`note` 说明。
- 按 Trace、Span、重试链重建：`internal/tracechain/analyze.go` 完成 trace 分组、raw-start 排序、显式父树、`retryChainId` 分组与 `retryOf` 边。
- 可回放查询输出展示并发区间：`cmd/tracechain replay` 输出到达序回放表 + 完整时间线；`query` 只输出时间线；`generate` 把全部产物写入 `artifacts/`。
- 异常片段与原始标识保留差异并 JSON 留存：`anomalies.json` 原样保留坏片段 `rawJson`、失败记录、缺失 Span 与不确定项；`identifier-diffs.json` 逐条保留 `rawValue → canonicalValue` 与 resolution。
- 缺失 Span 标注不确定：2 个悬空目标（`span-fraud-gateway`、`span-job-a1`）生成 `missingSpans` 与 `UNC-001..004`，树中以 `missingRef` + `[?UNCERTAIN]` 呈现，不补边。
- 本地 mock 乱序且保留版本/处理状态/失败记录：`testdata/mock_traces.json` 含 `meta.version=trace-mock/1.0`、`seed`、`outOfOrder`、`processingStatus`（normalized/processed/failed）与每条 `failures`；回放严格按 `arrivalSeq` 而非时间排序。

## 目录结构

```
cmd/tracechain/main.go            # CLI：generate / query / replay / serve
internal/tracechain/
  model_input.go                  # mock 数据模型（Dataset/RawRecord/RawFragment/Failure）
  types_summary.go                # 摘要领域模型（Span/Edge/Tree/CI/Obs/Issue/Summary）
  types_docs.go                   # replay / identifier / anomalies 文档模型与 Report
  canonical.go                    # 标识规范化（小写）、RFC3339 解析、固定逻辑时钟
  build.go                        # 到达序回放、去重合并、identifier diff、Build 编排
  observations.go                 # 并发区间扫描与 overlap/proximity/cross-trace 分析
  analyze.go                      # Trace/树/边/重试链/缺失/不确定/issue/计数装配
  render_timeline.go              # query-timeline.txt：概览、甘特条、CI、结构树
  render_sections.go              # 重试链、边、时间观测、UNC、异常、结论
  render_replay.go                # replay-output.txt 的固定列回放表
  jsonio.go                       # JSON/文本产物写出
  server.go                       # net/http 只读查询服务
  tracechain_test.go              # 计数/不变量/回放/标识/渲染/HTTP 测试
testdata/mock_traces.json         # 本地乱序 mock（22 records + 2 fragments）
scripts/verify.sh / smoke.sh      # 一键校验 / HTTP 冒烟
Makefile
artifacts/                        # generate 的产物（可重新生成）
```

## 快速开始

要求 Go 1.24+（`go.mod` 声明 `go 1.24`，仅依赖标准库；Go 1.27 同样可构建测试）。

```bash
make verify          # gofmt 检查 + vet + test + build + 重新生成 artifacts
make test            # 运行全部单元测试
make generate        # 生成 artifacts/ 下 7 个文件
make replay          # 打印“回放表 + 时间线”（即 artifacts/replay-output.txt）
make query           # 打印时间线（即 artifacts/query-timeline.txt）
make serve           # 在 127.0.0.1:18080 启动 HTTP 服务
PORT=18080 make smoke   # 构建并对运行中的服务做 curl 冒烟
```

也可以直接：

```bash
go run ./cmd/tracechain generate -data testdata/mock_traces.json -out artifacts
go run ./cmd/tracechain replay  -data testdata/mock_traces.json | less
go run ./cmd/tracechain serve   -addr 127.0.0.1:18080 -data testdata/mock_traces.json
```

## 产物（`artifacts/`，均由 `generate` 确定性重建）

| 文件 | schema | 内容 |
| --- | --- | --- |
| `mock-traces.json` | `trace-mock/1.0` | 本地 mock 数据集原样留存（22 条记录 + 2 个片段） |
| `replay-steps.json` | `tracechain.replay/v1` | 24 个到达序回放步骤（created/merged/rejected/fragment 与 spanCountAfter） |
| `trace-summary.json` | `tracechain.summary/v1` | 3 条 Trace、20 Span、19 边、2 重试链、22 并发区间、31/14/80 观测、缺失/不确定/issue 与计数 |
| `anomalies.json` | `tracechain.anomalies/v1` | 13 个 issue + 原始片段、5 条失败记录、2 缺失 Span、4 不确定项 |
| `identifier-diffs.json` | `tracechain.identifiers/v1` | 68 条原始→规范标识观测，其中 47 条发生大小写/形式变化 |
| `query-timeline.txt` | 文本报告 | 甘特条、并发区间、显式树、重试链、边、时间观测、UNC、异常与结论 |
| `replay-output.txt` | 文本报告 | 固定列回放表 + 完整时间线（可回放查询输出） |

确定性计数：`records=22 fragments=2 spans=20 edges=19(resolved=17/unresolved=2) retryChains=2 concurrencyIntervals=22 overlap=31 proximity=14 crossTrace=80 missingSpans=2 uncertainties=4 issues=13 failedSpans=5 identifierObservations=68 changes=47`；处理状态保留 `normalized=1 processed=19 failed=2`。

## HTTP API（`serve`，仅标准库 `net/http`）

- `GET /healthz` → `{"status":"ok","spans":20}`；非 GET 返回 405。
- `GET /api/summary` → `trace-summary.json` 同构文档。
- `GET /api/replay/steps` → `replay-steps.json`。
- `GET /api/anomalies` → `anomalies.json`。
- `GET /api/identifiers` → `identifier-diffs.json`。
- `GET /api/traces/{traceId}/timeline` → 单条 Trace 的时间线文本；`{traceId}` 接受原始大小写（如 `TRACE-ORDER-01`）或规范 id；未知 Trace 返回 404。
- `GET /api/traces/{traceId}` → 单条 Trace 的结构化 JSON。

## 判定算法要点

1. **规范标识**：`canonical = strings.ToLower(strings.TrimSpace(raw))`。`TRACE-ORDER-01` 与 `trace-order-01` 视为同一 Trace；`SPAN-DB-W2` 归一为 `span-db-w2` 后才能解析 `retryOf`。原始值、规范值与 resolution（`trace_context/own_identity/reference_resolved/reference_missing/grouping_key`）逐条留痕。
2. **到达序回放**：记录与片段合并为 `arrivalSeq=0..23` 的单一序列，严格按序号处理；乱序到达不影响最终时间线。相同规范 `(traceId,spanId)` 的重复投递合并为一个 Span，`recordIds/arrivalSeqs/processingStatuses` 全部保留，`processingStatus` 取最后一条，合并事件记 `duplicate_span_record`。空 `spanId` 记录拒绝索引（`missing_span_id`），但仍计入处理状态与标识观测。
3. **显式边**：每个 Span 至多产生一条 `parent_child` 边（来自首条记录的 `parentSpanId`）与一条 `retry` 边（来自 `retryOf`）。目标在同 Trace 存在则 `resolved`，否则 `unresolved + uncertain + note`，并进入 `missingSpans`；不做任何时间兜底连线。
4. **重试链**：按规范 `retryChainId` 分组、按 `attempt` 排序；`explicitRetryEdgeIds` 汇总链内 `retryOf` 边；悬空的首试目标使链 `broken=true` 并记录 `missingAttempts`（`rc-job-queue` 缺 `span-job-a1`）。
5. **并发区间**：对每条 Trace 的 Span 区间（时钟回拨的 `metrics.flush` 用 `min/max` 边界，`durationMs` 仍保留 -60）做端点扫描，相邻端点段内活跃 Span ≥2 即生成 `CI-xxx`；`activeSpanIds` 按规范 id 排序，`members` 按原始开始时间排序，甘特条用 60 列按 `floor(t*60/axis)` 定位并在轴端裁剪。
6. **时间观测分类**：正重叠生成 `overlapObservations`，并依据显式边/共同父节点标注 `ancestor_descendant`、`siblings`、`unlinked`；不重叠且间隙 ≤ `proximityWindowMs=120` 生成 `proximityObservations`（`inferred=false`）；跨 Trace 正重叠生成 `crossTraceObservations`，Trace 边界阻止任何调用推断。
7. **异常留存**：坏时间戳片段（`2026-12-07 09:00:00` 非 RFC3339）与缺 `spanId` 片段以 `rawJson` 原样归档；5 条失败记录（含 `CLOCK_SKEW`）进入 `failureRecords` 与 `failed_span` issue；时钟回拨额外生成 `time_inversion` 与 `processing_failed`。

## 验证

- `go test -count=1 ./...` 与 `go test -race ./internal/tracechain` 均通过（Go 1.24.4 与 Go 1.27.4 双工具链验证）。
- `go vet ./...`、`gofmt -l` 无告警/差异；`scripts/verify.sh` 一键完成格式、vet、测试、构建与产物再生成。
- `scripts/smoke.sh` 对真实 HTTP 服务验证 healthz/405、各 JSON 端点计数、原始 Trace id 时间线与 404。
- 确定性计数由单元测试断言锁定（见 `TestBuildCountsAndSchema`）：22 记录 / 2 片段 / 20 Span / 19 边（17 解析、2 悬空）/ 2 重试链 / 22 并发区间 / 31 重叠 / 14 邻近 / 80 跨 Trace / 2 缺失 Span / 4 不确定 / 13 issue / 5 失败 Span / 68 标识观测（47 变化）。
- 产物可重复：同一 fixture 与固定逻辑时钟下，多次 `generate` 输出逐字节稳定；`replay-steps.json`、`identifier-diffs.json`、`mock-traces.json` 采用与参考实现相同的 schema 字段顺序与 Go JSON 缩进/转义，文本报告的头部、三条 Trace 的甘特/CI/树、重试链、边、邻近观测、UNC 与异常段落均与既定版式逐行对齐。

## 设计取舍

- 仅用标准库（`encoding/json`、`net/http`、`flag`、`time`、`strings`、`sort`、`testing`），无第三方依赖，便于离线与审计。
- 所有时间数学基于固定基准 `2026-12-07T01:00:00Z` 与 mock 内时间，不读取当前时钟，保证回放与产物可重复。
- 观测集合使用确定性排序输出；数组顺序反映稳定的分析遍历，不携带因果语义。
