# 变更说明事实链恢复服务（Go 1.24 标准库）

仅使用 Go 1.24 标准库（`net/http` + `encoding/json` + `os` 文件持久化，
无第三方依赖）实现的发布变更说明服务：从**提交、故障、回滚记录**恢复事实链，
按发布版本关联来源，按流程推进复核与调序，把人工摘要与已发布快照去重后
投递为 JSON 文件；撤回事件只改对应段落，旧故障不进入新公告；冲突摘要来自
本地 mock；回滚事件撤销后相关说明重新审查，并保留失败记录、处理状态与来源。

## 需求条款 → 实现位置

| 需求 | 实现 |
| --- | --- |
| 从提交/故障/回滚恢复事实链 | `internal/factchain/recover.go`：三类记录按版本聚合，生成 `features/fixes/changes/incidents/rollbacks` 段落，段落携带 `source_refs` 与稳定 `fact_key` |
| Go 1.24 标准库服务 | `go.mod` 声明 `go 1.24`；仅用标准库；`cmd/server` 为 HTTP 服务 |
| 按发布版本关联来源 | 所有记录带 `release_version`；恢复只读取目标版本；`GET /v1/releases/{v}`、`GET /v1/commits|incidents|rollbacks` |
| 流程推进 + 允许调整说明顺序 | 阶段 `draft→recovered→reviewing→ordered→delivered`；`POST .../review/start`、`POST .../order`（全量/部分顺序，缺失项追加），调序写段落历史与审计 |
| 人工摘要与已发布快照去重后投递 JSON | `internal/service/delivery.go`：按 `dedup_key` + 来源引用合并，来源并集、去重计数、原子写 `data/deliveries/change-notes-<version>.json`，每次投递生成修订号 |
| 撤回事件只更新对应段落 | `internal/service/lifecycle.go` `Withdraw`：按段落 ID 或 `kind:id` 来源精确定位，仅改写受影响段落状态/历史；其他段落状态不变；撤回事实在重新投递时不会被摘要/快照重建 |
| 旧故障不能带入新公告 | 恢复的版本过滤 + 投递来源/文本校验；种子中 `v1.9.0` 的 `INC-1001` 永远不出现在 `v2.4.0` 产物中，但记录在库保留 |
| 从本地 mock 获得冲突摘要 | `testdata/mock/conflicts.json`（`//go:embed` 嵌入）+ `internal/factchain/conflicts.go` 结合当前记录计算 `open/flagged/resolved`；`GET /v1/conflicts/summary?release=v2.4.0` |
| 回滚撤销 → 相关说明重新审查，保留失败记录/状态/来源 | `RevokeRollback`：回滚置 `revoked` 并追加时间线；关联段落置 `rereview` 并留历史；返回 `failure_record`（故障）、`retained_sources`、完整时间线；重复撤销 409 |

## 目录

- `assets.go`：`//go:embed testdata/...`，保证任意工作目录下种子与 mock 一致。
- `internal/domain`：实体、阶段/状态枚举、投递文档与冲突摘要 DTO。
- `internal/store`：按表 JSON 存储（读写锁、临时文件 + rename 原子写、ID 计数）。
- `internal/seed`：加载 `testdata/seed/*.json` 种子。
- `internal/factchain`：事实链恢复与本地冲突摘要评估。
- `internal/service`：流程动作、调序、去重投递、撤回、回滚撤销。
- `internal/httpapi`：标准库 `ServeMux`（Go 1.22+ 方法/路径通配模式）JSON 接口。
- `cmd/server`：HTTP 服务；`cmd/demo`：86 项不变量的端到端场景校验。
- `testdata/seed`：发布、6 条提交、3 条故障、2 条回滚、3 条人工摘要、2 份已发布快照。
- `testdata/mock/conflicts.json`：4 条本地冲突用例（重复事实/状态不一致/旧故障泄漏/顺序冲突）。

## 运行

```bash
go run ./cmd/server -addr :8080 -data data
# 首次启动自动加载嵌入种子；之后复用 data/tables 下的 JSON 留存。

# 端到端场景（86 项检查，默认使用全新临时数据目录，可重复运行）
go run ./cmd/demo
go run ./cmd/demo -data data   # 也可写入指定目录并保留投递产物

go test ./...                   # 服务层 + HTTP 层测试（均使用 t.TempDir）
go test -race ./internal/...    # 竞态检测
```

## HTTP 接口（`application/json`）

流程类：

- `GET /healthz`
- `GET /v1/releases` / `GET /v1/releases/{version}`（返回按当前顺序排列的段落与状态计数）
- `POST /v1/releases/{version}/recover`：从提交/故障/回滚恢复事实链（幂等，保留复核状态）
- `POST /v1/releases/{version}/review/start`：`recovered → reviewing`
- `POST /v1/releases/{version}/paragraphs/{id}/review`：body `{"decision":"approve|request_changes|reject","actor":"...","comment":"..."}`
- `POST /v1/releases/{version}/order`：body `{"order":["P-...", ...],"actor":"..."}`；未列出段落按原顺序追加
- `POST /v1/releases/{version}/deliver`：合并人工摘要 + 已发布快照去重，写 JSON 投递文件，修订号递增
- `GET /v1/releases/{version}/delivery?revision=N`：读取某次投递（省略取最新）
- `POST /v1/releases/{version}/summaries`：追加人工摘要

事件与来源查询：

- `POST /v1/withdrawals`：body `{"release_version":"v2.4.0","target_type":"paragraph|source","target_id":"P-... 或 rollback:RB-2041","reason":"...","actor":"..."}`
- `GET /v1/withdrawals`
- `POST /v1/rollbacks/{id}/revoke`：body 可选 `{"reason":"...","actor":"..."}`
- `GET /v1/rollbacks` / `GET /v1/rollbacks/{id}`（含 `failure_record` 与关联段落）
- `GET /v1/incidents` / `GET /v1/incidents/{id}`、`GET /v1/commits`、`GET /v1/snapshots`
- `GET /v1/conflicts/summary?release=v2.4.0`
- `GET /v1/audit`

错误映射：`not_found→404`、`conflict→409`（如重复撤销、撤回已撤回段落、未恢复先复核）、
`invalid_request→400`；`ServeMux` 对方法不匹配返回 405。

## 种子场景（v2.4.0）

- 当前版本来源：提交 `C-2400`（批量调度改造，被 `RB-2041` 回滚）、修复 `C-2401`、
  流式导出 `C-2402`、令牌单飞 `C-2403`；故障 `INC-2041`（短信延迟/丢失，resolved）、
  `INC-2042`（导出内存，resolved）；回滚 `RB-2041`（初始 `active`）。
- 旧版本 `v1.9.0`：故障 `INC-1001`（支付重复入账）、回滚 `RB-1001` 与快照 `PS-1900`，
  仅用于验证“旧故障不能带入新公告”，记录始终保留。
- 人工摘要 `HS-2401/2402/2403` 与 rc 快照 `PS-2401` 的 `SP-2401-1/3` 构成两对重复事实；
  `SP-2401-2`（12 月 10 日维护窗口）为快照独有项。
- 完整演示顺序：恢复 → 冲突摘要 → 复核 → 调序 → 投递 r1（8 项、去重 5 条、
  三来源合并）→ 撤回 `P-commit-C-2403` → 投递 r2（7 项）→ 撤销 `RB-2041`
  （3 段 `rereview`，`INC-2041` 等失败记录与来源保留）→ 重新复核 → 投递 r3。

## 持久化产物

- `data/tables/*.json`：各表留存（releases/commits/incidents/rollbacks/paragraphs/
  withdrawals/manual_summaries/published_snapshots/deliveries/audit_events/counters），
  全部临时文件 + rename 原子写。
- `data/deliveries/change-notes-<version>.json`：最终投递的变更说明文档（含 items、
  sources、origins、dedup 报告、修订号与撤回段落 ID）。
- `data/deliveries/change-notes.json`：最近一次投递的稳定文件名镜像，便于文件消费方读取。

## 测试

- `internal/service/service_test.go`、`internal/service/flow_test.go`：事实链版本隔离、
  幂等恢复、调序校验、去重投递与落盘、撤回爆炸半径与防复活、来源撤回、回滚撤销保留与
  持久化重开、冲突摘要状态。
- `internal/httpapi/http_test.go`：路由/状态码/错误映射与完整 HTTP 流程。
- `cmd/demo`：可执行的端到端不变量校验，输出 `[check PASS/FAIL]` 与 `DEMO_OK`。
