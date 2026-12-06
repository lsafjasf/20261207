# 20261207

Repository initialized for 20261207.

## 多仓库发布版本依赖迁移编排（repomigrate，Go 1.24 仅标准库）

按依赖顺序把多个仓库迁移到目标发布版本：由仓库依赖图做拓扑分层得到批次，
再按批次执行。每个仓库的切换都是事务式的：先建立回滚点，依次通过
“目标已发布 → 受影响下游已确认 → 发布版本约束满足”闸门，才切换版本；
切换后从**本地 mock** 读取构建结果复核，构建/测试失败立即按回滚点恢复旧版本。
部分仓库失败只把后继批次置为暂停；已完成批次与已完整迁移的仓库保持终态，
不产生半升级状态。处理回执（含运行证据、批次与阻塞项）、执行记录与回滚点
按批次归档为 JSON；已发布版本回退必须重新校验，受影响仓库未确认时保留旧版本。

### 规格与实现对照

| 要求 | 实现 |
| --- | --- |
| 多仓库按依赖顺序迁移 | `internal/migrate/graph.go`：依赖图、Kahn/DFS 拓扑分层（层=批次）、环检测；`executor.go` 按批次号顺序执行 |
| 计算仓库与发布版本依赖 | `semver.go`（`>= > < <= = == != ^ ~`）与 `plan.go`（逐发布版本约束求值、计划态/候选态校验）；`go.mod` 声明 `go 1.24`，仅用标准库 |
| 失败不留半升级状态 | `executor.go`：切换前写 `RollbackPoint`（含全量版本快照），构建复核失败调用 `restorePointLocked` 恢复；闸门未过根本不切换；状态与归档均临时文件+rename 原子写 |
| 带运行证据的回执展示批次和阻塞项 | `types.go` 的 `Receipt/BatchRecord/RepoRecord/Blocker/BuildResult`；`render.go` 终端回执；产物 `archive/receipt.json`、`archive/demo-summary.json` |
| 执行记录与回滚点按批次归档 JSON | `archive.go` 写 `archive/batches/batch-N.execution.json` 与 `batch-N.rollback.json`，另有 `archive/receipt.json`、`archive/runs/<runId>/`、`archive/rollbacks/` |
| 部分仓库失败只暂停后继批次 | `Run` 中 `anyFailedBatch`：后续批次整体 `paused` 并记录 `predecessor_batch_failed`，不执行任何切换 |
| 已发布版本回退需重新校验 | `rollback.go`：回退时重新读取 `mock/builds.json` 中目标版本构建、在候选状态重算约束、重跑确认闸门 |
| 从本地 mock 读取构建结果 | `mock/builds.json` + `mock.go` 的 `BuildIndex`；编排器不执行真实构建 |
| 受影响仓库未确认时保留旧版本 | `mock/confirmations.json` + `EvaluateConfirmationGate`（直接下游）；前向迁移与回退共用同一闸门，未确认即 `retained/held` |
| 标准库 HTTP 服务 | `internal/migrate/http.go`（`net/http` + Go 1.22 方法路由）与 `main.go serve` |

### 快速运行

```sh
go test ./...          # 单元 + 场景 + HTTP + CLI 测试
go run .               # 等价 go run . demo：重置演示态并跑完整证据链，打印回执
go run . demo          # 同上，可加 -archive/-state/-manifest 等标志
go run . plan          # 只计算并打印批次/约束/确认/构建预检，写 archive/plan.json
go run . run           # 对 data/state.json 中当前状态执行迁移（-strict 时有阻塞则退出码 1）
go run . serve -addr :8080   # 启动 HTTP 服务
```

通用标志（所有子命令）：`-manifest`（默认 `mock/scenario.json`）、
`-archive`（默认 `archive`）、`-state`（默认 `data/state.json`）、
`-confirm-overlay`（默认 `data/confirmations.json`）。
`demo` 每次先把状态重置为清单当前版本并丢弃运行时确认覆盖层，保证可重复。

### 内置演示场景（`mock/`）

7 个仓库、3 个拓扑批次；构建结果与确认全部来自本地 mock：

| 批次 | 仓库 | 版本变化 | 演示结局 |
| --- | --- | --- | --- |
| batch-01（层 0） | `notify/mailer` | `v1.0.0 → v1.1.0` | 构建成功、下游 `jobs/scheduler` 已确认 → `migrated` |
| batch-01（层 0） | `platform/kit` | `v1.4.2 → v1.5.0` | 构建成功、两个直接下游均确认 → `migrated` |
| batch-02（层 1） | `auth/token` | `v2.0.1 → v2.1.0` | 约束 `kit >= v1.5.0` 满足、mock 构建 41/41 → `migrated` |
| batch-02（层 1） | `jobs/scheduler` | `v2.3.0 → v2.4.0` | 受影响仓库 `ingest/worker` 确认 `false` → 不切换，保留 `v2.3.0`（`retained`） |
| batch-02（层 1） | `pay/ledger` | `v3.1.0 → v3.2.0` | mock 构建失败（`mock-build-ledger-320-fail`）→ 按回滚点恢复 `v3.1.0`（`rolled_back`） |
| batch-03（层 2） | `edge/gateway` | `v1.9.0 → v1.10.0` | 前驱批次失败 → `paused`，保留 `v1.9.0` |
| batch-03（层 2） | `ingest/worker` | `v0.9.0 → v0.10.0` | 同上 → `paused`，保留 `v0.9.0` |

`demo` 随后追加三次回退处置并归档：

1. `pay/ledger → v3.0.0`：回退目标 mock 构建失败 → `rejected`，保留 `v3.1.0`。
2. `auth/token → v2.0.1`：回退构建成功、候选约束全部满足，但受影响的
   `edge/gateway` 对 `v2.0.1` 未确认 → `held`，保留 `v2.1.0`。
3. 登记 `edge/gateway` 确认后再次回退 → `succeeded`，`auth/token` 变为 `v2.0.1`。

完整终端证据见 `artifacts/demo-run.log`；结构化证据见 `archive/demo-summary.json`
与 `archive/rollbacks/*.json`。

### HTTP 接口（`go run . serve`）

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/healthz` | 健康检查 |
| GET | `/api/v1/plan` | 计算批次、依赖边、约束/确认预检与 mock 构建预览 |
| POST | `/api/v1/runs` | 按当前状态执行完整批次迁移，返回处理回执 |
| GET | `/api/v1/receipt` | 读取最新回执（`archive/receipt.json`） |
| GET | `/api/v1/batches` | 最新批次记录与已归档执行文件列表 |
| GET | `/api/v1/state` | 当前各仓库生效版本 |
| GET | `/api/v1/mock/builds` | 本地 mock 构建结果索引 |
| POST | `/api/v1/rollback` | 已发布版本回退（重新校验 + 确认闸门） |
| POST | `/api/v1/confirmations` | 登记受影响仓库确认并持久化覆盖层 |

示例：

```sh
go run . serve -addr :8080
curl -s localhost:8080/api/v1/plan
curl -s -X POST localhost:8080/api/v1/runs
curl -s -X POST localhost:8080/api/v1/rollback \
  -H 'Content-Type: application/json' \
  -d '{"repo":"auth/token","toVersion":"v2.0.1","operator":"ops"}'
curl -s -X POST localhost:8080/api/v1/confirmations \
  -H 'Content-Type: application/json' \
  -d '{"repo":"edge/gateway","forUpstream":"auth/token","forVersion":"v2.0.1","confirmed":true,"by":"gateway-oncall"}'
curl -s -X POST localhost:8080/api/v1/rollback \
  -H 'Content-Type: application/json' \
  -d '{"repo":"auth/token","toVersion":"v2.0.1"}'
```

CLI 等价操作：

```sh
go run . rollback -repo auth/token -to v2.0.1 -operator ops
go run . confirm -repo edge/gateway -upstream auth/token -version v2.0.1 -by gateway-oncall
```

### 归档布局

```text
archive/
  receipt.json                         # 最新处理回执：批次、阻塞项、证据摘要
  plan.json                            # 最新依赖/版本计划
  demo-summary.json                     # demo 全链路汇总（回执 + 三次回退 + 确认）
  batches/
    batch-01.execution.json            # 批次执行记录：每仓库动作链与运行证据
    batch-01.rollback.json             # 批次回滚点：切换前版本、全量状态快照、恢复证据
    batch-02.execution.json
    batch-02.rollback.json
    batch-03.execution.json
    batch-03.rollback.json
  rollbacks/<rb-id>-<repo>-<version>.json   # 每次显式回退的重新校验记录
  runs/mig-20261207-0041/receipt.json       # 每次运行回执的历史归档
data/
  state.json                           # 当前生效版本（原子写）
  confirmations.json                   # 运行时确认覆盖层（`confirm`/HTTP 写入）
```

### 行为保证

- **依赖顺序**：批次是依赖图的拓扑层；同层仓库互不依赖，层内按 ID 排序保证确定性。
- **无半升级**：版本切换只发生在全部前置闸门通过之后；切换后构建复核失败必恢复回滚点；
  每个仓库终态只能是清单当前版本或目标版本（测试 `TestCanonicalScenarioBatchRun` 断言）。
- **故障半径**：批次内单个仓库失败只回滚该仓库；前驱批次失败后所有后继批次暂停，
  不影响已完成批次。
- **回退不轻信**：回退目标必须是已发布版本，且重新读取 mock 构建成功、候选状态约束
  全部满足、直接受影响仓库全部确认；否则 `rejected`/`held` 且状态不变。
- **证据可追溯**：每条记录带时间戳、动作序列、`buildId`、测试计数、校验和、
  mock 证据行与阻塞项代码；JSON 全部经临时文件 + rename 原子落盘。

### 测试

```sh
go test -count=1 ./...        # 16+ 用例：semver 约束、拓扑分层/环、 canonical 场景、
                              # 回退生命周期、全成功链路、HTTP 接口、CLI demo/参数
go vet ./...
gofmt -l .
```
