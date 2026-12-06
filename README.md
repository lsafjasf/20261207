# 记忆溯源与逐句回查服务（Go 1.24，仅标准库）

回答使用某条记忆时，服务必须说明它具体影响了哪一段。生成结果不是一句
笼统的“引用了记忆”，而是把 `memory_id`、`source_id`、片段序号、字符区间、
采用理由和匹配得分绑定到每一条生成句子。所有历史、撤销、人工删除、去重
归档和重生成记录都写入本地 JSON。

## 需求与实现对照

| 需求 | 实现位置 | 行为 |
| --- | --- | --- |
| 记忆标识绑定到生成片段 | `internal/domain/model.go` 的 `Binding`、`Sentence` | 每个句子记录 `memory_id/source_id/segment_index/affected_span/reason/score` |
| 逐句回查 | `internal/service/trace.go`、`GET /v1/sentences/{sid}/trace` | 返回影响该句的全部记忆、来源、片段区间、评审事件和重生成历史 |
| 可逐步确认 | `internal/service/review.go`、`.../review/start`、`.../review`、`.../sentences/{sid}/review` | 只能确认当前下一句；冲突主题确认一条后其余候选显式拒绝并留下理由 |
| 采用理由与冲突不静默择一 | `internal/mock/fixtures/memories.json`、`internal/service/generation.go` | 本地 mock 同时给出 7 天 / 14 天两条相似但冲突的退款记忆，两条都生成候选 |
| 撤销后结论失效、不能暗中召回 | `internal/service/lifecycle.go`、`internal/service/recall.go` | 撤销级联把绑定句子和答案置为 `invalid`，历史绑定保留；召回只返回 `active` 且来源未删除的记忆 |
| 来源删除后重新生成 | `internal/service/source.go` | 先归档旧答案，再逐句重生成；无法替代时显式失效，冲突替代品只列为候选 |
| 保留资源租约、处理状态与调用方 | `RegenerationRun`、`Archive`、`Lease` | 运行记录保存原调用方、请求操作人、租约 ID/持有人/状态、旧/新处理状态 |
| 人工删除与旧答案去重 | `internal/service/archive.go` | 删除前去重绑定并归档，随后释放租约；归档带 `DedupeReport` |
| JSON 原子持久化 | `internal/store/store.go` | 单一 `state.json`，临时文件 + `fsync` + `rename`，重启可恢复 |

## 核心语义

- **片段级归因**：`segment_index` 是答案中的第几句，`affected_span` 是该句内的字符区间；回查直接返回是哪条记忆影响了哪一段。
- **冲突显式化**：同一 `conflict_group` 中内容不同的记忆会生成多条待确认句子。确认其中一条会读取其绑定并把同组其他待确认句标记为 `rejected`，拒绝理由里写明被选中的句子 ID。不会用相似记忆悄悄替换。
- **撤销级联**：`POST /v1/memories/{id}/revoke` 在同一把锁内把记忆置为 `revoked`，遍历所有绑定它的未拒绝句子置为 `invalid`，对应答案置为 `invalidated`，旧绑定不清空。`POST /v1/recall` 和生成上下文只读取可用记忆，撤销项作为排除原因返回。
- **来源删除重生成**：`POST /v1/sources/{id}/delete` 先归档旧答案（去重并保留租约快照），再按原句主题寻找仍可用的记忆。若替代记忆与原来的冲突组相同，只生成“需要人工选择”的占位句，不自动绑定；管理员通过 `select-memory` 明确选一条后再确认。无候选时句子显式失效。
- **资源租约**：答案生成时创建 `answer:<answerId>` 租约，持有人为原调用方；来源删除重生成复用原租约 ID，`RegenerationRun` 和 `Archive` 都保留租约快照。人工删除答案后租约置为 `released`。
- **处理状态与调用方**：`RegenerationRun` 同时保留原句 `processing_state`、新状态、原 `caller` 和本次 `requested_by`，来源删除不抹掉历史。
- **去重归档**：归档前按“文本 + 绑定记忆/来源 + 状态”合并重复句子，按“记忆 + 来源 + 理由”合并重复绑定，并记录删除前后的句子/绑定计数。

## 目录结构

| 路径 | 职责 |
| --- | --- |
| `internal/domain` | 来源、记忆、句子绑定、租约、答案、冲突、评审、归档、重生成和状态结构 |
| `internal/store` | 单文件原子 JSON 持久化与重载 |
| `internal/mock` | 嵌入的确定性本地 mock 来源与记忆（含冲突退款记忆） |
| `internal/service` | 召回、生成、逐句确认、回查、撤销、来源删除、重生成、归档 |
| `internal/httpapi` | Go 1.24 `net/http` 方法路由 JSON 管理接口 |
| `cmd/server` | HTTP 服务入口，支持优雅关闭 |
| `cmd/demo` | 固定时钟端到端剧本与 78 项不变量检查 |
| `internal/mock/fixtures/*.json` | `//go:embed` 嵌入的本地 mock 种子 |

## 运行

```bash
go test ./...
go test -race ./...

go run ./cmd/demo                 # 三组剧本，全部通过时退出码 0
go run ./cmd/demo -data out/demo  # 保留每组的 state.json

go run ./cmd/server -addr :8080 -data data
```

服务启动时默认把本地 mock 合并到空/缺项状态；`-seed=false` 可关闭。状态写入
`data/state.json`，重复启动不会重复插入同一批 mock。

## HTTP 接口

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| `GET` | `/healthz` | 服务版本、schema、Go 版本和状态文件位置 |
| `GET` | `/v1/sources`、`/v1/sources/{id}` | 来源与删除状态 |
| `POST` | `/v1/sources/{id}/delete` | `{actor,reason,caller}`，归档并重生成受影响句子 |
| `GET` | `/v1/memories?include_revoked=1` | 记忆列表，默认只看 active |
| `POST` | `/v1/memories` | 手工加入记忆，需 `source_id/topic/content/keywords` |
| `GET` | `/v1/memories/{id}` | 单条记忆与撤销状态 |
| `POST` | `/v1/memories/{id}/revoke` | `{actor,reason}`，级联结论失效 |
| `POST` | `/v1/recall` | `{question}`，显式召回并返回排除原因与冲突 |
| `POST` | `/v1/answers` | `{question, caller, lease_ttl_seconds}`，生成逐句绑定答案 |
| `GET` | `/v1/answers`、`/v1/answers/{id}` | 答案与句子、冲突、租约 |
| `POST` | `/v1/answers/{id}/review/start` | 进入逐句确认阶段 |
| `GET` | `/v1/answers/{id}/review` | 当前下一句、待确认/确认/拒绝/失效计数 |
| `POST` | `/v1/answers/{id}/sentences/{sid}/review` | `{decision:confirm|reject, actor, reason}`；只能处理当前下一句 |
| `POST` | `/v1/answers/{id}/sentences/{sid}/select-memory` | `{memory_id,actor,reason}`，在重生成冲突中人工选忆 |
| `GET` | `/v1/answers/{id}/sentences/{sid}/trace` | 回答内逐句回查 |
| `GET` | `/v1/sentences/{sid}/trace` | 仅凭句子 ID 回查 |
| `POST` | `/v1/answers/{id}/archive` | 手工归档旧答案 |
| `POST` | `/v1/answers/{id}/delete`、`DELETE /v1/answers/{id}` | 归档、去重并释放租约后删除 |
| `GET` | `/v1/archives`、`/v1/regenerations`、`/v1/reviews`、`/v1/audit` | 历史记录 |

错误映射：不存在 `404`，重复撤销/来源已删除/越序确认/冲突操作 `409`，
参数错误 `400`；方法不匹配由 `ServeMux` 返回 `405`。

## 本地 mock 与演示剧本

- `SRC-HANDBOOK`：内部退款手册，记忆 `MEM-REFUND-7` 说 7 天；
- `SRC-PORTAL`：商家门户公告，记忆 `MEM-REFUND-14` 说 14 天；
- 两条记忆属于同一 `refund-window` 冲突组，关键词相同、内容相反；
- 另有发货时效和客服时间两条无冲突记忆用于来源删除与人工删除场景。

`cmd/demo` 固定时钟为 `2026-12-07 09:00 +08:00`：

1. 生成退款答案 → 两条冲突候选都带绑定理由 → 逐句回查 → 越序确认被拒绝 → 确认第一条，另一条自动拒绝并写理由；
2. 确认一条结论后撤销其记忆 → 句子/答案失效、历史绑定仍可回查、召回显式排除、新答案不复用撤销记忆、全部撤销后生成返回 `no valid memory`；
3. 确认门户记忆后删除门户来源 → 旧答案去重归档、租约 ID 和原调用方保留、重生成遇到 7 天冲突记忆只生成待选择句 → 人工选定 7 天记忆并重新确认 → 手工删除答案并释放租约 → 重载 JSON 校验归档、重生成和来源删除历史仍在。

输出结尾应为三行 `DEMO_OK`（27 + 16 + 35 = 78 项检查，0 失败）。

## 持久化内容

`state.json` 聚合以下内容：`sources`、`memories`、`answers`、`leases`、
`archives`、`regenerations`、`reviews`、`audit` 和 `counters`。每个归档答案
包含当时的句子、绑定、状态、调用方和租约快照，以及重复项删除报告。所有
写操作都先写临时文件并 `fsync`，再原子替换正式文件。
