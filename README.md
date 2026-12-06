# 20261207 · 偏好纠正后的缓存影响定位与安全重算服务

Go 1.24（仅标准库）实现的本地服务：当用户纠正一条偏好后，旧偏好派生的摘要、推荐与缓存可能仍然残留。服务沿**引用图**反向遍历定位全部受影响对象，核对**差异范围**与**资源租约**，只重算并更新未锁定内容；被租约锁定的摘要保留旧值且不被自动改写；已发送结果进入只追加的历史；重算异常项连同执行记录保留在**待重算列表**中可重试；纠正版本、锁定结果快照与回退点均以 JSON 文件持久化并保留旧值。内置本地 mock 模拟新旧两套偏好（`golang v1` → `rust v2`），`cmd/demo` 会跑完整剧情并执行 39 项不变量断言。

## 需求与实现对照

| 任务要点 | 实现位置 | 行为 |
| --- | --- | --- |
| Go 1.24 标准库服务 | `go.mod`（`go 1.24`，无第三方依赖）、`cmd/server`、`internal/httpapi` | `net/http` 方法路由 + `log/slog`，支持优雅关闭 |
| 沿引用图定位受影响对象 | `internal/graph/graph.go` | 边按“依赖方 → 被引用方”存储，从偏好根做确定性反向 BFS，输出深度与引用路径 |
| 异常项执行保留 + 待重算列表 | `internal/engine/reconcile.go`、`ops.go`、`data/pending_recompute.json` | 失败生成 `PendingItem`，每次尝试追加 `Execution{attempt,at,ok,error}`；重试成功后置 `resolved` 但记录保留，并级联刷新缓存 |
| 纠正版本保留旧值 | `internal/engine/correct.go`、`data/corrections.json` | 记录 `from_version/to_version/old_value/new_value`、原因、操作人、关联回退点与报告 |
| 锁定结果保留旧值 | `internal/engine/seed.go`、`ops.go`、`data/locks.json` | 租约记录 owner/TTL/到期时间与 `locked_content` 旧值快照；有效租约阻断改写 |
| 回退点保留旧值 | `correct.go`、`data/rollback_points.json`、`Rollback` | 纠正前冻结偏好旧值与全部 9 个对象快照；可执行回退恢复 |
| JSON 文件记录 | `internal/store/store.go` | 9 个 JSON 聚合文件，临时文件 + `rename` 原子写，进程重启可重载 |
| 只更新未锁定内容 | `reconcileEntry` | 决策：`updated / unchanged / skipped_locked / retained_history / pending_recompute` |
| 已发送结果保留历史 | `seed.go` 的 `sent_result` 事件、`data/history.json` | 历史只追加；`digest`/`delivery` 节点永远 `retained_history` |
| 本地 mock 新旧偏好 | `internal/mock/mock.go` | `golang`/`rust` 两套确定性摘要/文章/视频内容，可注入对象级故障 |
| 锁定摘要不自动改写 + 核对差异范围与租约 | `internal/model.ReconcileReport`、`data/reconcile_reports.json` | 每个对象给出旧值、候选新值、决策、路径与 `LeaseCheck{active,owner,expires_at}` |

## 快速开始

```bash
# 运行端到端剧情（写入 ./data/*.json 与 ./out/demo-result.json，全部断言通过时退出码 0）
go run ./cmd/demo

# 或使用 Makefile
make demo

# 测试（含 -race 可选）
go test ./...
go test -race -count=1 ./...

# 启动 HTTP 服务（默认 :8080，数据目录 ./data）
go run ./cmd/server -addr :8080 -data ./data
```

`cmd/demo` 使用固定时钟 `2026-12-07 09:00 +08:00`：播种时创建 4 小时有效的复核租约 `lock-summary-weekly`（锁定周摘要）与 30 分钟的迁移租约 `lock-cache-articles`；随后时钟前进 2 小时，使短租约过期、长租约仍有效，从而在同一次对账中同时验证“有效租约跳过”和“过期租约放行”。

## 剧情中的引用图

```text
pref:u-1001:feed.topic
  ├─ summary:u-1001:weekly ── caches ── cache:u-1001:summary-weekly
  │      └─ references ── rec:u-1001:articles ── caches ── cache:u-1001:rec-articles
  ├─ rec:u-1001:articles ── caches ── cache:u-1001:rec-articles
  ├─ rec:u-1001:videos   ── caches ── cache:u-1001:rec-videos
  └─ (三个 cache) ── references ── digest:u-1001:w48 ── delivers ── delivery:u-1001:w48
```

纠正 `golang(v1) → rust(v2)` 后，反向 BFS 命中全部 9 个节点。默认剧情结果：偏好根与未锁定的文章推荐/文章缓存更新到 rust；被 4 小时租约锁定的周摘要保持 golang 旧值（报告中附带 rust 候选值仅供差异核对，不落地）；视频推荐因 mock 503 进入待重算列表；视频缓存先保持旧镜像，重试成功后级联更新；已发送摘要包与投递回执永久保留 golang 历史；过期的文章缓存租约不阻断更新。最后执行回退点，全部对象恢复旧值。

## HTTP API 示例

```bash
go run ./cmd/server -addr :8080 -data ./data

curl -s -X POST localhost:8080/api/scenario/seed            # 播种旧偏好场景
curl -s -X POST localhost:8080/api/mock/faults \
  -H 'Content-Type: application/json' \
  -d '{"object_id":"rec:u-1001:videos","fault":true,"message":"503"}'
curl -s -X POST localhost:8080/api/preferences/correct \
  -H 'Content-Type: application/json' \
  -d '{"user_id":"u-1001","key":"feed.topic","new_value":"rust","reason":"用户纠正","operator":"u-1001"}'
curl -s 'localhost:8080/api/queue?status=open'              # 待重算列表（含执行记录）
curl -s -X POST localhost:8080/api/mock/faults \
  -H 'Content-Type: application/json' \
  -d '{"object_id":"rec:u-1001:videos","fault":false}'
curl -s -X POST localhost:8080/api/queue/retry \
  -H 'Content-Type: application/json' -d '{"object_id":"rec:u-1001:videos"}'
curl -s localhost:8080/api/reports                            # 差异范围 + 租约核对报告
curl -s localhost:8080/api/corrections                        # 纠正版本（保留旧值）
curl -s localhost:8080/api/locks                             # 租约与锁定旧值快照
curl -s -X POST localhost:8080/api/locks \
  -H 'Content-Type: application/json' \
  -d '{"object_id":"summary:u-1001:weekly","owner":"review-bot","ttl_seconds":14400}'
curl -s -X POST localhost:8080/api/locks/lock-summary-weekly/release
curl -s localhost:8080/api/rollbacks                          # 回退点
curl -s -X POST localhost:8080/api/rollbacks/rb-0001/execute
curl -s localhost:8080/api/history                            # 只追加历史（含已发送结果）
```

主要只读端点：`GET /healthz`、`GET /api`、`GET /api/graph`、`GET /api/objects[/{id}]`、`GET /api/preferences`、`GET /api/queue`、`GET /api/corrections`、`GET /api/locks`、`GET /api/rollbacks`、`GET /api/history`、`GET /api/reports`。错误映射为 `400`（参数）、`404`（不存在）、`409`（同值纠正/租约冲突）、`500`。

## JSON 记录文件（`-data` 目录，默认 `./data`）

- `corrections.json`：纠正版本序列，每条含 `from_version/to_version/old_value/new_value` 与关联 `rollback_point_id/report_id`。
- `rollback_points.json`：纠正前快照，`preference_value` 为旧值，`object_snapshots` 保存全部对象旧内容/版本/状态，执行回退后补 `executed_at`。
- `locks.json`：资源租约，`locked_content` 固化加锁时的旧结果；`status` 随时钟在 `active/expired/released` 间演进。
- `pending_recompute.json`：异常待重算项，含 `graph_path`、`attempts`、`status` 与完整 `executions`（失败/成功均保留）。
- `history.json`：只追加事件流；`sent_result` 的 payload 冻结已发送摘要包与引用对象版本。
- `reconcile_reports.json`：每次纠正的差异范围报告，逐对象给出决策、旧/新内容、路径与租约核对。
- `graph.json`、`objects.json`、`preferences.json`：引用图、当前对象状态与偏好当前值。

## 关键语义

- **影响定位**：图边方向为“依赖方 → 被依赖方”。偏好纠正从根节点沿反向边 BFS，得到传递依赖闭包与最短引用路径；遍历邻居按 ID 排序，保证报告与测试确定性。
- **租约核对**：每个受影响对象取最近一条锁记录，用可注入时钟判定 `now < expires_at` 且未撤销。有效租约 → `skipped_locked`，对象内容不动，报告仍计算候选新值用于核对差异范围；过期租约状态落为 `expired` 且不再阻断；释放走 `release`。
- **重算顺序与级联**：按 BFS 深度对账，缓存节点的 builder 镜像其 `caches` 目标的当前内容，因此目标先刷新、缓存后一致；待重算项重试成功后会级联刷新直接依赖它的未锁定缓存。
- **历史不可变**：`digest`/`delivery` 节点与 `history.json` 中的 `sent_result` 永不被纠正流程改写；回退只恢复当前对象与偏好，不删除任何历史与纠正记录。
- **持久化**：所有写操作在 `Store.Update` 临界区内完成状态变更并把 9 个文件经 `*.tmp` + `rename` 原子落盘；测试用 `t.TempDir()`，demo 用固定时钟与独立数据目录，可重复运行。

## 目录结构与测试

```text
cmd/demo/main.go,verify.go   端到端剧情 + 39 项断言 + out/demo-result.json
cmd/server/main.go           HTTP 服务入口（信号优雅关闭）
internal/model               领域类型与决策/状态常量
internal/graph               引用图与反向 BFS 影响分析（含单测）
internal/mock                新旧偏好 mock 内容与故障注入
internal/store               JSON 原子持久化与状态聚合
internal/engine              纠正事务、对账策略、待重算/租约/回退（含单测）
internal/httpapi             net/http 路由与处理器（含 httptest 端到端测试）
```

`go test ./...` 覆盖图遍历顺序/深度、完整纠正剧情（含租约过期、异常保留、重试级联、JSON 重载、回退）、锁冲突生命周期、参数校验以及 HTTP 全链路；`go test -race ./...` 同样通过。运行 `go run ./cmd/demo` 应看到结尾 `DEMO OK：… 39 项断言，失败 0 项`。
