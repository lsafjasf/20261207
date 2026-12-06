# reviewd — 提交图与批次评审服务

仅依赖 Go 1.24 标准库的服务，用于维护存在依赖关系的提交图，并把可独立合并的
评审按服务接口版本切分。人工调整（撤回、变基、优先级、重新入队）与合并回退点
全部归档为本地 JSON 文件；git 侧信息由进程内本地 mock 提供，无需真实仓库。

## 解决的问题

- 连续提交存在依赖时，单条审查会漏掉组合风险：服务以提交图 + 连通分量方式把
  依赖链和文件重叠改动归入同一评审，互不相交的改动拆成独立评审。
- 前置提交被撤回时，后继评审级联失效，后继提交标记为 `invalid` 但保留运行编号。
- 变基后节点用基于内容的 `patch_id` 重新识别：旧节点标记 `rebased`，新 SHA
  生成新节点，后继节点的父链接自动改挂到替换节点。
- 批次合并失败时只回退当前提交：前序已合并提交、批次编号与处理状态全部保留，
  冲突排除后可对同一批次重试。

## 目录结构

| 路径 | 职责 |
| --- | --- |
| `cmd/reviewd` | HTTP 服务入口 |
| `internal/domain` | 提交、评审、批次、回退点、人工调整等领域类型 |
| `internal/store` | JSON 归档（临时文件 + rename 原子写入） |
| `internal/mock` | 本地 mock：补丁顺序、文件重叠、变基（新 SHA/同 PatchID） |
| `internal/graph` | 提交图、撤回失效、变比重识别、评审规划、批次合并与单提交回退 |
| `internal/httpapi` | 版本化 HTTP 接口（统一前缀 `/api/v1`） |

## 运行

```bash
go run ./cmd/reviewd -addr :8080 -data data
```

`-fail-commit <编号>` 可让指定运行编号的提交合并失败，用于演示单提交回退。

## 核心 API（均在 `/api/v1` 下）

- `POST /mock/commits`：向本地 mock 录入提交（SHA、父提交、文件、接口、版本）
- `POST /mock/commits/{sha}/rebase`：mock 侧变基，生成新 SHA
- `POST /commits`：把 mock 提交注册进提交图，分配单调运行编号
- `POST /commits/{id}/withdraw`：撤回提交，后继评审级联失效
- `POST /commits/{id}/rebase`：按 `patch_id` 重识别变基节点并改挂父链接
- `POST /commits/{id}/requeue`：前置链恢复后重新入队，运行编号不变
- `POST /reviews/plan`：按接口版本 + 依赖/重叠连通分量重建评审
- `POST /batches`：为某接口版本创建版本化批次
- `POST /batches/{no}/merge`：按拓扑补丁顺序合并，失败仅回退当前提交
- `GET /archive/rollbacks`、`GET /archive/adjustments`：查询归档审计记录

## JSON 归档

`-data` 目录下生成六个文件：`commits.json`、`reviews.json`、`batches.json`、
`rollback_points.json`、`manual_adjustments.json`、`counters.json`。计数器只增
不减，因此回退不会复用或丢失运行编号。

## 测试

```bash
go test -race ./...
```

测试覆盖：运行编号与父链接解析、撤回级联失效、变基 PatchID 重识别与子节点改挂、
按版本/重叠切分独立评审、合并失败仅回退当前提交并可重试、JSON 归档重载，以及
完整 HTTP 端到端流程。
