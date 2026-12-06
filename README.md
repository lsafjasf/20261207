# 会话摘要合并成长记忆服务（memorymerge）

Go 1.24、仅使用标准库实现的本地服务。把多个会话摘要合并成长期记忆时，**事实（fact）、偏好（preference）、临时任务（task）** 三类内容严格分账；合并按类型、时间和来源去重，重复叙述只累计出现次数与来源引用；拆分、合并、提升、冲突裁决都走“准备预览 → 令牌确认”的逐步操作服务；冲突摘要、操作台账和历史版本全部落为 JSON 文件；临时任务不会自动升级为长期事实；被删除会话成为墓碑，回放其旧摘要会被拒绝并记入失败台账。内置确定性 mock 回放，跑完剧情后自动核对失败记录与历史快照，57 项不变量全部通过时退出码为 0。

## 需求与实现对照

| 题面要点 | 实现位置 | 行为与可复核证据 |
| --- | --- | --- |
| Go 1.24 标准库服务 | `go.mod`（`go 1.24`，无 `require`）、`cmd/memoryd`、`internal/httpapi` | 只用 `net/http`、`encoding/json`、`os`、`sync`、`crypto/sha256` 等标准库；已用 Go 1.24.4 与本机默认 Go 1.27 分别跑通 `go test ./...` |
| 事实/偏好/临时任务不混 | `internal/memory/model.go`（`KindFact/KindPreference/KindTask`、`Memory.Temporary`）、`internal/memory/ingest.go` | 三类独立存储与过滤；指纹混入 kind；合并预览拒绝跨类型（`kind_mismatch`）；拆分片段必须与原记忆同类型 |
| 按类型、时间、来源去重 | `internal/memory/normalize.go`、`ingest.go` | 内容指纹 `sha256(kind + 去标点/空白/大小写的文本)[:16]`；同一陈述跨来源、跨时间合并为一条，累计 `Occurrences` 与 `Sources[]{session_id,source,item_id,seen_at}`；`FirstSeenAt/LastSeenAt` 记录时间维度 |
| 重复事件幂等 | `ingest.go` 的 `findSourceRefLocked` | `(session_id,item_id)` 是事件级幂等键，同一条摘要重复投递不重复计数；mock 末尾对 16 个活跃事件整段重放，全部返回 `idempotent` |
| 逐步确认的拆分/合并 | `internal/memory/operations.go`、`apply.go` | `PrepareOperation` 返回带随机令牌与 10 分钟过期的计划和预览；`ConfirmOperation(id,token)` 才生效；支持 `merge`、`split`，另有 `promote`、`resolve_conflict`；错误令牌返回 `bad_confirmation_token`，重复确认幂等，可 `Cancel`，时钟越过有效期返回 `operation_expired` |
| 冲突摘要由 JSON 记录 | `internal/memory/types.go`（`Conflict`）、`ingest.go`（`detectConflictLocked`）、`data/conflicts.json` | 同主题同类型但 `value` 不同即开冲突：现行记忆保留，候选以 `conflicted` 状态入库，冲突两侧文本/值/来源完整记录；不自动覆盖 |
| 历史版本由 JSON 记录 | `internal/memory/service.go`（`HistoryEntry`）、`data/history.json` | 只追加历史：`memory_created/memory_merged/memory_split/memory_promoted/conflict_opened/conflict_resolved/operation_applied/session_deleted/ingest_rejected/snapshot`；记忆变更带 `before/after` 完整快照与版本号 |
| 临时上下文不自动升级 | `ingest.go`（task 建为 `Temporary=true`）、`apply.go` 的 `applyPromoteLocked` | 导入路径没有任何改类型逻辑；只有确认 `promote` 操作才把 task 变为 fact/preference 并写 `promoted_by/promoted_at`。剧情中 a3、c2 两条任务始终是 task，f1 经确认提升为偏好 |
| 被删除会话不能重新贡献 | `service.go` 的 `DeleteSession`、`ingest.go` 会话门控、`data/sessions.json`、`data/failures.json` | 删除即写 `deleted_at` 墓碑；此后该会话的每次导入整体拒绝（HTTP 409 / 领域码 `session_deleted`）并追加失败记录；mock 删除 `sess-mobile-04` 后重放，恰好产生第 3 条失败 |
| JSON 文件持久化 | `internal/memory/store.go` | 六个台账：`sessions/memories/conflicts/operations/history/failures.json`；临时文件 + `fsync` + `rename` 原子写，进程重启可重载，ID 续号 |
| 本地 mock 回放重复叙述 | `internal/mock/fixture.go`、`replay.go`、`phase_ops.go`、`phase_replay.go` | 7 个确定性会话（含 1 个异常批次、1 个随后删除的会话）；verbatim 重复叙述跨 3 个来源；固定虚拟时钟 `2026-12-01 09:00 +08:00`，结果可重复 |
| 核对失败记录与历史快照 | `internal/mock/semantic.go`、`internal/memory/verify.go`、`out/replay-report.json` | 57 项检查：失败码/条目明细、4 个快照摘要自洽、最终快照与 `memories.json` 摘要一致、重启式重载计数一致；任一失败退出码 1 |
| HTTP 服务 | `internal/httpapi/`、`cmd/memoryd` | Go 1.24 `ServeMux` 方法路由；`httptest` 端到端测试覆盖导入、查询、操作确认、删除会话 409、坏 JSON 400 |

## 快速开始

```bash
# 一键验收：gofmt 检查 + go vet + 全部测试 + 确定性 mock 回放（约几秒）
make verify

# 或直接运行回放（重置并重建 ./data/*.json 与 ./out/replay-report.json）
go run ./cmd/mockreplay

# 只跑测试（含竞态检测）
go test -count=1 ./...
go test -race -count=1 ./...

# 启动 HTTP 服务（默认 :8080，数据目录 ./data）
go run ./cmd/memoryd -addr :8080 -data-dir ./data

# HTTP 冒烟（随机端口 + 临时数据目录 + curl）
bash scripts/smoke.sh

# 独立验收脚本（自动寻找 PATH 上的 go，缺失时回退本机 Go 1.24）
bash scripts/verify.sh
```

`cmd/mockreplay` 常用参数：`-data-dir data`、`-report out/replay-report.json`、`-json`（stdout 输出完整报告）、`-quiet`（只打印 `MOCK REPLAY OK/FAILED`）。

## 目录结构

```text
go.mod                     模块 memorymerge，go 1.24，零第三方依赖
Makefile                   fmt/vet/test/race/build/replay/verify/server/smoke
scripts/verify.sh          独立验收脚本
scripts/smoke.sh           HTTP 冒烟脚本
cmd/memoryd/main.go        常驻 HTTP 服务入口（信号优雅关闭）
cmd/mockreplay/main.go     确定性回放入口（报告落盘 + 退出码）
internal/memory/
  model.go                 Kind/状态/Session/Memory/Snapshot 与摘要算法
  types.go                 Conflict/OperationPlan/History/Failure/输入输出类型与领域错误码
  normalize.go             文本归一化、指纹、快照摘要、ID/令牌
  store.go                 JSON 原子读写与台账文件定义
  service.go               服务门面：加载/持久化/查询/删除会话/快照/统计
  ingest.go                导入管线：幂等、去重、冲突检测、失败审计
  operations.go            Prepare/Confirm/Cancel 与四类操作的预览校验
  apply.go                 合并/拆分/提升/冲突裁决的实际生效逻辑
  verify.go                磁盘重载后的快照摘要与失败台账核对
  *_test.go                领域与操作测试
internal/httpapi/          net/http 路由、JSON 处理、错误码映射与测试
internal/mock/
  fixture.go              固定剧情数据（7 个会话、全部条目与时间）
  replay.go                回放引擎、检查项与报告
  phase_ops.go             取消/错令牌/合并/拆分/提升/两种冲突裁决
  phase_replay.go          删除会话 + 整段重复回放
  semantic.go             业务不变量与磁盘交叉核对
  replay_test.go           回放全绿且可重复
data/                      最近一次回放生成的六份 JSON 台账（随仓库提供样例）
out/replay-report.json     最近一次回放的 57 项检查报告
```

## HTTP API

所有请求/响应均为 JSON。领域错误返回 `{"error":{"code":"...","message":"..."}}`，状态码映射：`invalid_input/bad_confirmation_token` → 400；`*_not_found` → 404；`session_deleted/operation_state/operation_expired/kind_mismatch/conflict_not_open` → 409。

| 方法与路径 | 说明 |
| --- | --- |
| `GET /healthz` | 健康检查 |
| `GET /v1/stats` | 各台账计数 |
| `POST /v1/ingest` | 投递一个会话摘要（`SessionInput`），返回新建/去重/冲突/条目失败 |
| `GET /v1/sessions` · `DELETE /v1/sessions/{id}` | 会话台账与删除墓碑 |
| `GET /v1/memories?kind=&status=&q=` · `GET /v1/memories/{id}` | 记忆查询 |
| `GET /v1/conflicts?status=` · `GET /v1/conflicts/{id}` | 冲突摘要 |
| `POST /v1/operations/prepare` | 准备 `merge/split/promote/resolve_conflict`，返回计划与令牌 |
| `POST /v1/operations/{id}/confirm` |  body `{"token":"..."}` 确认生效 |
| `POST /v1/operations/{id}/cancel` | 取消待确认计划 |
| `GET /v1/operations` · `GET /v1/operations/{id}` | 操作台账 |
| `POST /v1/snapshots` | `{"label":"..."}` 写入历史快照 |
| `GET /v1/history?limit=` · `GET /v1/failures` | 历史版本与失败审计 |

典型两步确认：

```bash
# 1) 准备合并，拿到 token 与预览
curl -s -X POST localhost:8080/v1/operations/prepare -H 'Content-Type: application/json' -d '{
  "type":"merge","memory_ids":["mem-0011","mem-0012"],
  "canonical_text":"项目使用 Go 1.24，服务仅用标准库"
}'
# 2) 带令牌确认（令牌错误返回 400，计划保持 pending）
curl -s -X POST localhost:8080/v1/operations/op-0002/confirm \
  -H 'Content-Type: application/json' -d '{"token":"<prepare 返回的 token>"}'
```

## 回放剧情与核对口径

`internal/mock` 的剧情是一份确定性脚本，时钟从 `2026-12-01T09:00:00+08:00` 起按步骤前进，条目时间固定：

1. 异常批次 `sess-bad-00` 投递空文本与未知类型各一条，产生 2 条 `invalid_input` 失败，其余会话正常。
2. 六个叙事会话首轮导入：`sess-alice-01` 建立 5 条记忆；`sess-alice-02` 用另一来源逐字重复其中 3 条（去重累计）；`sess-work-03` 建立编辑器偏好、回放核对任务和一条“HTTP API + JSON 持久化”捆绑事实；`sess-mobile-04` 带来编辑器（Neovim→VS Code）与测试命令（make verify→go test）两个同主题不同取值的冲突候选，并第三次重复 Go 版本事实；`sess-notes-05` 带来两条同值不同表述的 Go 版本事实（留给合并）和一条“三类分账”临时任务（留给提升）；`sess-slack-06` 带来快照与确定性回放两条事实/偏好。首轮后共 15 条记忆、2 个开放冲突。
3. 操作阶段：一个跨任务合并提案准备后取消；两条 Go 版本笔记经“错误令牌被拒 → 正确令牌确认 → 重复确认幂等”合并为规范记忆；捆绑事实拆成两条；临时任务 f1 经确认提升为偏好；编辑器冲突按 `accept_candidate` 裁决（VS Code 候选成为现行，Neovim 被取代），测试命令冲突按 `keep_current` 裁决（保留 make verify）；跨类型合并与片段不足的拆分被校验拒绝。操作后共 17 条记忆。
4. 删除 `sess-mobile-04` 写墓碑与历史快照；随后把六个叙事会话整段重放：16 个活跃事件全部命中 `(session,item)` 幂等键，零新建；已删除会话被门控拒绝，产生 1 条 `session_deleted` 失败（明细含 `item_count=4`）。
5. 磁盘核对：重新从 `data/` 加载服务，校验 4 个快照的摘要自洽、最终快照摘要与 `memories.json` 完全一致、失败记录码计数为 `invalid_input:2 / session_deleted:1`、重载后计数不变。

最终计数（见 `out/replay-report.json`）：7 会话（1 已删除）、17 记忆（13 active、2 superseded、1 merged、1 split、0 conflicted）、2 冲突均已裁决、6 个操作计划（5 applied、1 canceled）、4 快照、3 失败记录、47 条历史；57 项检查全部通过。

## 设计取舍

- 去重不做模糊语义匹配：指纹只做归一化（大小写、空白、标点），“意思相近但措辞不同”的摘要保留为独立记忆，交给逐步确认的合并操作处理，避免把冲突误当重复吞掉。
- 冲突不自动裁决、临时任务不自动升级、删除会话不级联删历史记忆：这些都是需要可审计决策的边界，服务只记录事实并提供带令牌的确认通道。
- 持久化用“每集合一个 JSON 数组文件 + 原子 rename”，没有引入数据库或第三方依赖；数据量是本地单用户记忆场景，进程内互斥锁 + 原子文件足以保证崩溃一致性。
