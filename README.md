# 20261207 · 多语言多仓库代码问题证据路由服务

仅使用 Go 1.24 标准库（`net/http` + JSON 文件持久化，无第三方依赖）实现。
代码问题可能涉及多种语言和多个仓库：服务把问题按**服务、语言和依赖关系**
路由到本地 mock 中的混合语言代码证据，响应逐项可核对展示回答覆盖范围；
跨仓引用与未解决缺口保留差异后落到 JSON 文件。找不到实现时只登记缺口、
绝不猜测；仓库权限变化后相关结果立即失效，权限撤销时缓存片段立即删除，
并核对资源租约与权限。

## 需求与实现对照

| 任务要点 | 实现位置 | 行为 |
| --- | --- | --- |
| Go 1.24 标准库服务 | `go.mod`（`go 1.24`，无第三方依赖）、`cmd/server`、`internal/httpapi` | `net/http` 方法路由 + `log/slog`，支持优雅关闭 |
| 按服务/语言/依赖路由证据 | `internal/routing/query.go`、`coverage.go` | 先按服务、再按语言、符号与关键词匹配片段，再沿跨仓依赖边展开 |
| 逐项可核对的覆盖展示 | `domain.Coverage`、`query_records.json` | 每条响应给出候选服务数、命中语言、证据数、跨仓数、缺口数与完全覆盖结论 |
| 跨仓引用保留差异 | `mock/cross_repo_refs.json`、`attachCrossRefs` | 目标不可达、签名不一致均作为 `CrossRepoHit` + 缺口保留，不静默丢弃 |
| 找不到实现不猜测 | `openGap`（`implementation_not_found`） | 零证据时登记开放缺口并标记 `fully_covered=false` |
| 本地 mock 混合语言代码 | `mock/repos.json` | Go / Python / Rust / TypeScript 共 5 个仓库、8 个片段，含一个初始无权限仓库 |
| 权限变化后结果失效 | `internal/routing/permission.go` | 撤销立即删片段、释放租约、失效历史响应并追加权限事件 |
| 缓存片段立即删除 | `RevokeRepository` | 片段状态置 `deleted`、内容清空、记录删除时间 |
| 核对资源租约与权限 | `internal/routing/lease.go`、`helpers.go` | TTL 租约、持有人校验、过期清扫、`GET /api/v1/reconcile` 对账 |
| JSON 文件留存 | `internal/store` | 8 个集合文件，临时文件 + `rename` 原子写，进程重启可重载 |

## 快速开始

```bash
# 端到端剧情（固定时钟，32 项断言全部通过时退出码 0）
go run ./cmd/demo -data ./data/demo -out ./out/demo-result.json

# 测试（含竞态检查）
go test ./...
go test -race ./...

# HTTP 服务（默认 :8080，数据目录 ./data）
go run ./cmd/server -addr :8080 -data ./data -mock ./mock
```

`cmd/demo` 使用固定时钟 `2026-12-07 09:00 UTC`：先路由全部 5 个 mock
问题（含缺失实现与跨语言覆盖），再申请长短两个租约、推进时钟验证过期，
随后撤销 `repo-checkout-go` 权限，验证片段删除、租约强制释放、历史响应
失效、撤销后拒绝新证据与新租约，最后从 JSON 重新加载验证状态留存。

## HTTP API

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| POST | `/api/v1/queries` | 路由问题（body 可传 `question_id` 或临时条件） |
| GET  | `/api/v1/queries`、`/api/v1/queries/{id}` | 历史响应与单条覆盖详情 |
| GET  | `/api/v1/questions` | mock 问题清单 |
| GET  | `/api/v1/repositories`、`/api/v1/fragments` | 仓库权限与缓存片段状态 |
| GET  | `/api/v1/references` | 跨仓依赖边（含签名差异） |
| GET  | `/api/v1/gaps` | 未解决/已解决缺口 |
| POST | `/api/v1/gaps/{id}/resolve` | 证据恢复后关闭缺口 |
| POST | `/api/v1/leases` | 按片段申请带 TTL 的资源租约 |
| POST | `/api/v1/leases/{id}/release` | 校验持有人后释放租约 |
| POST | `/api/v1/leases/sweep` | 清扫过期租约 |
| POST | `/api/v1/repositories/{id}/revoke` | 撤销权限：删片段、放租约、失效响应 |
| POST | `/api/v1/repositories/{id}/grant` | 恢复权限并记录事件 |
| GET  | `/api/v1/permissions` | 只追加的权限变更事件流 |
| GET  | `/api/v1/reconcile` | 租约/权限/缓存一致性对账 |

错误映射为 `400`（参数或状态冲突）、`404`（实体不存在）、`500`。

## JSON 留存（`-data` 目录）

- `repositories.json`：仓库与权限状态，撤销时记录原因与时间。
- `fragments.json`：缓存片段、SHA-256 指纹、缓存状态与删除时间。
- `leases.json`：资源租约，含持有人、TTL、到期/释放时间与状态。
- `cross_repo_refs.json`：跨仓依赖边与签名是否一致。
- `questions.json`：mock 问题。
- `query_records.json`：逐项可核对的服务响应（证据、跨仓命中、缺口、覆盖）。
- `gaps.json`：未解决缺口，含原因码（如 `implementation_not_found`）。
- `permission_events.json`：权限变更只追加事件流。

## 目录结构

```text
cmd/server/main.go        HTTP 服务入口（信号优雅关闭）
cmd/demo/                 固定时钟端到端剧情与 32 项断言
internal/domain           领域模型、状态常量、可控时钟
internal/mockdata         本地 mock JSON 语料加载与指纹
internal/store            JSON 集合原子持久化与重载
internal/routing          证据路由、覆盖/缺口、租约、权限撤销、对账
internal/httpapi          net/http 路由、处理器与错误映射
mock/                     混合语言仓库、跨仓引用与问题 mock 数据
```
