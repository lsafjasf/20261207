# memoryd — 长期记忆删除与恢复治理服务

Go 1.24 标准库（`net/http`、`encoding/json`、`os`、`log/slog`）实现的本地服务。
长期记忆被删除后，旧会话回放、旧导入包、旧备份都不能把它重新生成；清除、
恢复与失败重试全部留下带版本号的处理回执和 JSON 快照。

## 需求落点

| 需求 | 实现 |
| --- | --- |
| 已删除记忆不能被旧会话/导入包重新生成 | `internal/service/ingest.go`：按记忆 ID、内容 `origin_key`、`derived_from` 三重检查墓碑；命中即拒收并写回执 |
| 维护删除墓碑与派生引用 | `internal/service/delete.go`：删除沿 `DerivedFrom` 级联，派生引用置为 `orphaned`；墓碑保留删除版本、范围、操作者、原因与快照 |
| 带版本信息的处理回执展示阻断位置 | `model.Receipt` 含单调 `version`、`status`、`processing_status`、`blocked_at` 与完整 `blocks[]`；`blocked_at.path` 指向具体 JSON 字段 |
| 清除范围/操作者/失败重试按版本投递 JSON | `PurgeBatch` 保存 scope、operator、每次 attempt 与 failures；每次尝试写 `data/purges/vNNNNNN-purge-NNNNNN.json` |
| 恢复只恢复允许内容 | `RestoreAllow` 限定 memory ID、kind、session、package、task；计划中显式列出 `added / updated / unchanged / excluded_by_scope` |
| 仍在运行的任务需重新确认 | 备份中 `running` 的任务恢复为 `awaiting_reconfirmation`，不会自动继续；`POST /api/tasks/{id}/confirm` 才转回 `running` |
| 从本地 mock 取得过期摘要 | `internal/mock` 确定性生成过期摘要；恢复计划将其标记为 `restore_expired_summary`，写入时 `content_source=local-mock` |
| 墓碑优先于旧备份，保留差异/状态/历史 | 恢复先判墓碑再判 allow-list；墓碑记录 `superseded_backups`；`RestoreRecord` 与 `HistorySnapshot` 保留 diff、处理状态、前后状态哈希 |

## 运行

```bash
go run ./cmd/memoryd -demo          # 跑完整本地场景并输出 JSON 报告
go run ./cmd/memoryd -addr :8080 -data data
go test ./...
go vet ./...
```

服务启动后状态写入 `data/state.json`（临时文件 + 原子重命名）。清除投递位于
`data/purges/`，历史快照位于 `data/history/`。

## 删除与阻断

`DELETE /api/memories/{id}` 请求体：

```json
{"operator":"user","reason":"privacy","include_derived":true}
```

删除会：

1. 为根记忆和所有派生记忆建立墓碑，记录删除版本与 `origin_keys`。
2. 将相关派生引用标记为 `orphaned`，并加入清除目标。
3. 按 `scope + operator` 生成清除批次；锁定的派生引用会令首次清除失败，
   失败位置写入回执 `blocked_at`，并投递一份带 failures 的 JSON。
4. 释放任务锁后调用重试，新版本再投递一份 JSON，旧文件不被覆盖。

`POST /api/sessions/{id}/replay` 与 `POST /api/imports` 都走同一套墓碑检查。
旧会话/导入包中的条目若命中墓碑 ID、旧 `origin_key` 或已删除派生源，会返回
`409`，回执 `blocked_at.path` 形如 `memories[0]`。

## 恢复流程

```bash
curl -X POST localhost:8080/api/restores/preview -d '{
  "backup_id":"backup-old",
  "operator":"restore-op",
  "allow":{"kinds":["preference","summary"],"include_derived":true}
}'
```

预览生成 `RestorePlan`，执行时重新生成计划并再次检查当前墓碑，避免预览后
新产生的删除被恢复。恢复结果包含：

- `record.diff`：允许/排除/墓碑阻断/过期摘要/待确认任务的差异范围。
- `record.status` 与 `receipt.processing_status`：`partial`、`blocked` 等处理状态。
- `record.snapshot_id`：只追加历史快照，含 `previous_id`、diff、前后状态哈希。
- `reconfirmation_required`：备份时仍在运行、尚未重新确认的任务。

执行请求可通过 `confirmed_tasks` 明确重新确认任务；未确认的任务落为
`awaiting_reconfirmation`。过期摘要只在墓碑检查通过后才会从本地 mock 取内容。

## HTTP 接口

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/healthz` | 健康检查 |
| GET/POST | `/api/memories` | 列出/创建长期记忆 |
| GET/DELETE | `/api/memories/{id}` | 查看/删除（删除返回墓碑、清除批次、回执、快照） |
| GET | `/api/memories/{id}/references` | 派生引用及 orphaned/locked 状态 |
| GET | `/api/tombstones` / `/api/tombstones/{id}` | 墓碑与 `superseded_backups` |
| GET | `/api/receipts` / `/api/receipts/{id}` | 版本化处理回执与阻断位置 |
| POST | `/api/sessions/{id}/replay` | 旧会话回放（墓碑优先） |
| POST | `/api/imports` | 导入包写入（墓碑优先） |
| GET | `/api/purges` / `/api/purges/{id}` | 清除批次、attempts、failures、投递文件 |
| POST | `/api/purges/{id}/retry` | 失败重试；新版本投递新 JSON |
| GET | `/api/tasks` / `/api/tasks/{id}` | 任务状态与重新确认信息 |
| POST | `/api/tasks/{id}/confirm` | 重新确认任务并解除相关锁 |
| POST/GET | `/api/backups` / `/api/backups/{id}` | 备份快照 |
| POST | `/api/restores/preview` | 只生成差异计划，不写记忆 |
| POST/GET | `/api/restores` / `/api/restores/{id}` | 执行/查询恢复记录 |
| GET | `/api/history` / `/api/history/{id}` | 删除与恢复的只追加历史快照 |
| GET | `/api/mock/summaries` / `/api/mock/summaries/{id}` | 本地 mock 过期摘要 |

## 目录

- `internal/model` — 记忆、墓碑、派生引用、回执、清除、恢复、历史类型
- `internal/store` — 单文档状态持久化与原子 JSON 写入
- `internal/service` — 删除级联、墓碑检查、清除投递/重试、恢复计划与执行
- `internal/mock` — 确定性的旧会话、旧导入包、旧备份和过期摘要
- `internal/httpapi` — `net/http` 方法路由与 JSON 编解码
- `cmd/memoryd` — HTTP 入口与本地演示
