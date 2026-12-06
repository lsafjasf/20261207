# 个性化结果可解释与偏好版本追踪服务（Go 1.24 标准库）

仅使用 Go 1.24 标准库（`net/http` + `encoding/json` + `os`/`crypto` + `embed`，
无第三方依赖）实现的本地服务：当个性化排序结果发生变化时，给出**是哪些偏好、
哪个记忆版本、贡献了多少排序影响**的可解释因素；异常排序项（排名跳变、分数
跃升）在接口响应中保留并附带解释；关闭某项偏好后把结果快照写成 JSON 文件；
删除偏好后解释理由同步失效、相关解释项立即消失。解释与快照严格租户隔离，
敏感记忆只输出脱敏因素，绝不携带原文。

`cmd/demo` 是本任务的可执行规格：它按 `artifacts/runs/demo.log` 的同一剧本
运行 14 项不变量检查，全部通过时输出 `DEMO_OK`，且固定时钟下输出与黄金日志
在归一化内容哈希后逐字节一致（见 `internal/demo/scenario_test.go`）。

## 需求条款 → 实现位置

| 需求 | 实现 |
| --- | --- |
| Go 1.24 标准库服务 | `go.mod` 声明 `go 1.24`；仅导入标准库；`cmd/server` 为 HTTP 服务，`cmd/demo` 为端到端场景 |
| 追踪记忆版本 | `internal/service/service.go`：每条偏好带 `version`，每次关闭/删除/启用递增；每租户维护只追加的 `Revision` 轨迹（种子 v1 → 关闭 pref-hike v2 → 删除 pref-health v3），结果与快照携带 `memory_revision`、`memory_versions` |
| 追踪排序影响 | `internal/ranker/ranker.go`（引擎 `mock-rule-ranker/v1`）：基线按基础分排序，个性化分 = 基础分 + 活跃偏好贡献；输出 `baseline_rank`、当前 `rank`、`delta=baseline-rank`；关闭前后用 `Diff` 计算每个候选的 `before/after/delta/attribution` |
| 异常项保留并展示可解释因素 | 异常规则 `delta>=3 → rank_jump`、累计贡献 `>=0.5 → score_boost`；响应返回全部 12 个候选，异常项带 `anomaly_tags` 与 `explanations`（偏好 ID、版本、因素类型、`contrib`、`uplift`、`redacted`），并附 `anomalies` 摘要 |
| 关闭个性化 → JSON 快照 | `internal/service/actions.go` `Disable`：置 `disabled`、版本 +1、追加轨迹、重算结果与 diff，`internal/snapshot` 原子写 `snapshots/<tenant>/snap-<UTC秒>-preference-disabled-<pref>-<sha256前6位>.json`；快照为完整信封（元数据 + 结果 + diff），且不再引用被关闭偏好的因素 |
| 解释不暴露其他租户/敏感记忆 | 所有查询按 `tenant_id` 过滤；敏感行 `SensitiveText` 的 JSON tag 为 `-`，因素只输出 `sensitive_preference_applied` + `redacted:true` 与数值；`PrivacyTokens` + `snapshot.ScanPrivacy` 扫描响应与全部快照中的跨租户 ID、敏感标记/原文 |
| 删除偏好 → 理由同步失效 | `Reason` 记录 ID 为 `reason:<tenant>:<pref>:<candidate>`；`Delete` 在同一把锁内把该偏好的全部 active 理由置 `invalidated`（带 `invalidated_at`、`invalidate_reason`），删除快照保留 `invalidated_reasons` 墓碑 |
| 本地 mock 模拟候选排序 | `mock/ranker.json`（根目录 `assets.go` 用 `//go:embed` 嵌入）：2 个租户、6 条偏好（t-demo 4 条含 1 条敏感；t-b 2 条含 1 条敏感）、12 个候选、10 条贡献规则；任意工作目录下结果一致 |
| 删除后相关解释项同步消失 | 删除/关闭后立即用当前活跃偏好重算排名；后续结果与删除快照的 `result.items[].explanations` 中不再出现该偏好；测试断言 pref-health 与已关闭的 pref-hike 因素均消失 |

## 目录

- `assets.go`：`//go:embed mock/ranker.json`，保证任意工作目录种子一致。
- `mock/ranker.json`：本地 mock 排序数据（租户、偏好/记忆、候选、贡献规则）。
- `internal/domain`：实体、状态枚举、响应 DTO、快照信封与错误体。
- `internal/ranker`：基线排名、贡献计分、异常判定、前后 diff 与展示排序。
- `internal/snapshot`：快照信封序列化、内容哈希文件名、临时文件 + rename 原子写、隐私扫描。
- `internal/service`：租户隔离的有状态服务（种子、版本轨迹、理由登记/失效、关闭/删除、快照编排）。
- `internal/httpapi`：标准库 `ServeMux`（Go 1.22+ 方法/路径模式）JSON 接口与测试。
- `internal/demo`：黄金剧本的端到端场景与 14 项检查（含与 `artifacts/runs/demo.log` 的等价测试）。
- `cmd/demo`：场景命令；`cmd/server`：HTTP 服务（`-demo` 可直接跑同一剧本）。

## 运行

```bash
go test -count=1 ./...          # 全部单元/集成测试（含黄金日志等价测试）
go test -race ./internal/...    # 竞态检测
go vet ./...

# 端到端场景：默认使用真实时钟，清理并重建 ./snapshots，打印与 demo.log 同构的剧本
go run ./cmd/demo
# 冻结时钟/run id 可复现黄金时间戳前缀（内容哈希仍随快照 ID 变化）
go run ./cmd/demo -now 2026-12-06T17:32:18.280046749Z \
  -run-id run-20261206T173218.280046749-6375fb
go run ./cmd/demo -root /tmp/pref-demo          # 快照写到 /tmp/pref-demo/snapshots

# HTTP 服务
go run ./cmd/server -addr 127.0.0.1:8080 -root .
go run ./cmd/server -demo -root /tmp/pref-demo   # 兼容入口：跑场景后退出
```

场景固定数据（与黄金日志一致）：初始 t-demo 前六名为
`cand-lakeside-walk(1.1333,#09,Δ+8,rank_jump+score_boost)`、
`cand-ridge-hike(1.1200,#05,Δ+3,rank_jump+score_boost)`、
`cand-coffee-shop(1.0500,#02,Δ-1)`、
`cand-yoga-studio(0.8300,#08,Δ+4,rank_jump)`、
`cand-budget-market(0.8000,#10,Δ+5,rank_jump)`、
`cand-cinema(0.7200,#01,Δ-5)`；异常项恰为 4 个。关闭 `pref-hike` 后 12 个
候选排名全部变动，diff 前八条按 `|Δ|` 降序、ID 升序展示；删除 `pref-health`
同步失效 2 条理由（lakeside、yoga）。

## HTTP 接口（`application/json`）

- `GET /healthz`
- `GET /api/v1/tenants/{tenant}/preferences`：偏好列表（敏感行无原文）
- `GET /api/v1/tenants/{tenant}/memory-versions`：当前版本 map 与只追加轨迹
- `GET /api/v1/tenants/{tenant}/results`：当前个性化排序（含异常与解释因素）
- `GET /api/v1/tenants/{tenant}/reasons?status=active|invalidated`
- `POST /api/v1/tenants/{tenant}/preferences/{pref}/disable`：关闭并写快照
- `POST /api/v1/tenants/{tenant}/preferences/{pref}/enable`：重新启用
- `DELETE /api/v1/tenants/{tenant}/preferences/{pref}`：删除、理由同步失效并写快照
- `GET /api/v1/tenants/{tenant}/snapshots`：该租户快照文件列表
- `GET /api/v1/snapshots/{tenant}/{file}`：读取单个快照（防路径穿越）

状态约定：未知租户/偏好 `404`（`tenant_not_found`/`preference_not_found`/
`snapshot_not_found`），重复关闭/删除 `409`。

## 快照与隐私不变量

- 文件名：`snap-<UTC yyyyMMddtHHmmssZ>-preference-<disabled|deleted>-<prefID>-<sha256(内容)前6位>.json`。
- 快照信封包含 `snapshot_schema`、`tenant_id`、`created_at`、`scenario_run_id`、
  `event/action`、触发偏好版本、`memory_revision`、`memory_versions`、完整
  `result`（排序 + 异常 + 解释）；关闭快照带 `diff`，删除快照带
  `invalidated_reasons` 墓碑。
- 任何 t-demo 响应/快照都不含租户 B 的偏好 ID（`pref-b-*`）、租户 ID `t-b`、
  敏感标记（`SECRET-HEALTH-0032-ALPHA`、`SECRET-TENANT-B-0032-BETA`）或敏感原文；
  即使是租户 B 自己的响应，敏感记忆也只以脱敏因素出现。`cmd/demo` 与测试会
  对全部快照文件执行这些扫描。
