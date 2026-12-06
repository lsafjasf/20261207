# Memory Export Service

Go 1.24 标准库实现的租户记忆导出/导入服务。导出包为 ZIP，内部只包含最小化字段的 JSON 文件，并在 `manifest.json.field_catalog` 中逐项说明用途。服务内置本地 mock 敏感样例，用于验证脱敏、用途范围和删除墓碑语义。

## 运行

```bash
go run ./cmd/server -addr :8080 -seed=true
```

默认在 `:8080` 启动并初始化本地 mock 租户 `tenant-local-mock`，用途为 `tenant-migration`。只依赖 Go 标准库。

## 角色与裁剪

| 角色 | 可导出资源 | 可读取记忆范围 |
| --- | --- | --- |
| `owner` / `admin` | `memories`, `validation_runs`, `tombstones`, `authorizations` | `private`, `team`, `tenant` |
| `member` | `memories` | 本人 `private` 和租户内 `team` |
| `viewer` | `memories` | 本人 `private` |
| `auditor` | `validation_runs`, `tombstones`, `authorizations` | 无记忆正文 |

导出请求必须携带 `tenant_id`、`actor_id`、`role` 和 `purpose`。`resources`/`memory_scopes` 为空时使用角色默认范围；显式传入时取角色能力与请求范围的交集。租户之外的数据不会进入包，记录还必须匹配导出用途。

## 导出包

典型目录：

```text
manifest.json
memories.json
validation_runs.json
snapshots/tombstones/tombstones-v000001.json
snapshots/tombstones/tombstones-v000002.json
snapshots/authorizations/authorizations-v000001.json
snapshots/authorizations/authorizations-v000002.json
```

- `manifest.json` 记录包 ID、租户、用途、角色、资源范围、文件 SHA-256、记录数，以及 `field_catalog` 中每个导出字段的用途和敏感级别。
- `excluded_fields` 说明本地敏感字段、凭据等为何永不导出。
- 记忆正文、标题、校验执行结果中的邮箱、手机号、令牌、密钥等会替换为 `[REDACTED:...]`。本地 `sensitive_fields` 从不进入导出包。
- 校验记录保留 `status`、`check`、结构化 `execution_result`、`result_preview` 和 `result_sha256`，但结果中的敏感键值先脱敏。
- 删除墓碑与授权记录按 `version` 分组，每版本形成独立 JSON 快照。

## 导入语义

- 先校验 ZIP 路径、大小、manifest、文件完整性（SHA-256）以及租户和用途一致性。
- 删除墓碑优先处理。已有或新导入的墓碑均永久生效，旧快照中的同 ID 记忆不会再被恢复。
- 只恢复请求资源、记忆范围和用途都允许的记录；超范围记录写入失败记录，不写入存储。
- 同 ID 且内容不同时，不自动覆盖；生成 `pending_review` 冲突，保存 `current` 与 `incoming` 双方来源、版本、SHA-256、原始脱敏载荷和时间。
- 导入任务保留 `status`、`processing_state`、计数和 `failures`。冲突未处理时为 `pending_review` / `awaiting_review`。
- 审核接受导入方时仍重新检查用途、范围和墓碑。墓碑存在则拒绝恢复，并把 `tombstone_wins` 写入失败记录。

## HTTP API

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| `GET` | `/healthz` | 健康检查 |
| `POST` | `/v1/exports` | 创建导出包，返回 `package_id`、下载地址和 manifest |
| `GET` | `/v1/exports/{id}` | 下载 ZIP；可带 `X-Tenant-ID` 做租户边界检查 |
| `GET` | `/v1/exports/{id}/manifest` | 查看字段用途与文件清单 |
| `POST` | `/v1/imports` | 导入 ZIP（JSON base64、`application/zip` 或 multipart） |
| `GET` | `/v1/imports/{id}` | 查询导入状态、处理状态和失败记录 |
| `GET` | `/v1/imports/{id}/conflicts` | 列出待审/已审冲突 |
| `POST` | `/v1/imports/{id}/conflicts/{cid}/resolve` | 审核冲突 |
| `POST` | `/v1/mock/seed` | 重新初始化本地 mock 数据 |

创建导出：

```bash
curl -s http://localhost:8080/v1/exports \
  -H 'Content-Type: application/json' \
  -d '{
    "tenant_id":"tenant-local-mock",
    "actor_id":"admin-demo",
    "role":"admin",
    "purpose":"tenant-migration",
    "resources":["memories","validation_runs","tombstones","authorizations"],
    "memory_scopes":["private","team","tenant"]
  }'
```

导入 multipart：

```bash
curl -s http://localhost:8080/v1/imports \
  -F tenant_id=tenant-local-mock \
  -F actor_id=admin-demo \
  -F role=admin \
  -F purpose=tenant-migration \
  -F package=@package.zip
```

审核冲突：

```bash
curl -s http://localhost:8080/v1/imports/IMP_ID/conflicts/CF_ID/resolve \
  -H 'Content-Type: application/json' \
  -d '{"tenant_id":"tenant-local-mock","actor_id":"reviewer","role":"admin","decision":"accept_incoming"}'
```

`decision` 支持 `keep_current` 和 `accept_incoming`。

## 本地 Mock

`SeedMock` 会写入邮箱、电话、API token、Bearer token 等明显虚构的敏感样例。原始值只存在于本地存储和 mock 的 `sensitive_fields`，导出包只保留脱敏标记，用于验证最小化和脱敏路径。

## 校验

```bash
go test -race ./...
go vet ./...
```

测试覆盖租户隔离、角色/范围裁剪、字段用途目录、敏感值泄漏、版本化墓碑/授权快照、用途拒绝、墓碑优先、导入冲突双来源、审核失败记录和 HTTP 往返。

本地服务不实现真实身份认证；`tenant_id`、`actor_id`、`role` 由请求声明，部署时应在可信网关上完成认证与授权。
