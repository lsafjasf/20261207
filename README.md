# 20261207

Repository initialized for 20261207.

## 兴趣标签推断授权服务

Go 1.24 标准库实现的 HTTP 服务。系统从模糊证据推断兴趣标签，但在用户
逐项明确授权之前，推断标签永远不能进入个性化上下文；授权可随时撤回，
撤回立即停用标签并释放相关缓存租约。所有授权快照与使用记录保留旧值后
追加持久化到单个 JSON 文件。

### 运行

```sh
go run ./cmd/interestd -addr :8080 -data data
```

### 阶段状态机（逐项启用）

每个推断标签独立维护阶段，非法迁移返回 `409`：

- `inferred`：本地 mock 证据推断产生，低置信度（0.28–0.58），零授权。
- `authorized`：用户对单个标签明确授权，请求必须声明 `purpose`。
- `enabled`：授权后再显式启用，只有该阶段能进入个性化上下文。
- `disabled`：暂停使用但保留授权，可直接回到 `enabled`。
- `revoked`：终态。撤回后标签立即停用，缓存代际 `cacheVersion` 同步递增，
  该标签的全部未释放租约被强制释放。

### 核心保证

- 未授权不进上下文：`GET /api/users/{userId}/context` 只返回 `enabled`
  标签；`inferred` / `authorized` / `disabled` / `revoked` 全部过滤，
  每次拒绝都写一条 `allowed=false` 的使用记录。
- 留痕可审计：每次阶段迁移追加 `AuthorizationSnapshot`，保存
  `oldPhase` 与 `newPhase`；每次上下文请求追加 `UsageRecord`。
- JSON 持久化：`data/consent-journal.json` 采用临时文件 + 原子替换写入，
  包含 items、snapshots、usage、leases、sequence 与 cacheVersion，重启恢复。
- 撤回即失效：撤回在同一把锁内完成状态翻转、缓存代际递增与租约释放，
  `GET /api/reconcile` 核对“无活跃租约指向已撤回标签”和“历史快照覆盖”。
- 本地 mock 证据：`MockEvidenceSource` 按 `(userID, round)` 确定性生成
  模糊行为信号，无任何网络或外部依赖。

### 接口

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| POST | `/api/users/{userId}/infer` | 运行 mock 推断，标签去重，新标签为 `inferred` |
| GET  | `/api/users/{userId}/items` | 列出用户的推断标签与阶段 |
| POST | `/api/items/{itemId}/authorize` | 逐项明确授权（body 需 `userId`、`purpose`） |
| POST | `/api/items/{itemId}/enable` | 启用已授权标签 |
| POST | `/api/items/{itemId}/disable` | 停用但保留授权 |
| POST | `/api/items/{itemId}/revoke` | 撤回授权，立即失效并释放租约 |
| GET  | `/api/users/{userId}/context` | 个性化上下文，仅含 `enabled` 标签 |
| GET  | `/api/users/{userId}/usage` | 使用记录（含拒绝） |
| GET  | `/api/users/{userId}/snapshots` | 授权快照历史（含旧阶段） |
| GET  | `/api/items/{itemId}/history?userId=` | 单标签完整授权历史 |
| POST | `/api/items/{itemId}/leases` | 为 `enabled` 标签申请带 TTL 的资源租约 |
| POST | `/api/leases/{leaseId}/release` | 释放租约（跨用户返回 `403`） |
| GET  | `/api/users/{userId}/leases` | 未释放且未过期的租约 |
| GET  | `/api/reconcile` | 租约与历史快照一致性对账 |

### 测试

```sh
go test ./...
go test -race ./...
```

测试覆盖：模糊证据确定性、未授权标签拦截、阶段迁移约束、撤回联动缓存
失效与租约释放、TTL 过期、跨用户访问拒绝，以及 JSON 落盘后的重启恢复。
