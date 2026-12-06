# speakerdesk

会议重连后说话人锚点系统。Go 1.24、仅标准库，无任何第三方依赖。

## 解决的问题

会议重连后，新转写可能覆盖旧的说话人标签。系统通过每句锚点把
“转写内容”与“说话人归属”解耦：重连只更新文本和时间区间，锚点不动。

## 架构

| 包 | 职责 |
| --- | --- |
| `domain` | 说话人、句子、锚点、候选、修订、租约、检查点等领域类型 |
| `internal/anchor` | 每句锚点存储；重连摄入不覆盖锚点，支持快照/恢复 |
| `internal/candidate` | 本地 mock：声纹余弦相似度、时间重叠/邻接、人工归属三类候选 |
| `internal/lease` | 资源租约：TTL、持有者互斥、续租、释放与过期清理 |
| `internal/revision` | append-only 修订日志，保留旧值并原子写入 JSON |
| `internal/summary` | 按说话人聚合，脏标记驱动，只重算受影响说话人 |
| `internal/service` | 门面，串联上述子系统并持久化整体状态 |
| `internal/httpapi` | `net/http` 控制入口（Go 1.22+ 方法路由） |
| `internal/seed` | 确定性演示数据，覆盖重连与低置信场景 |
| `cmd/serverd` | 可执行服务，含租约后台清理与优雅关闭 |

## 关键不变量

- mock 只产出 `pending` 候选，绝不自动改派；低置信（< 0.6）句子保持 `unassigned`。
- 逐句改派必须同时持有有效租约和未使用的检查点。
- 每次改派/回滚都生成保留旧值的 `Revision`，落到 `revisions.json`。
- 摘要只对受影响说话人增量重算，不全量扫描。
- 状态通过临时文件 + rename 原子写入 `state.json`。

## 运行

```bash
go run ./cmd/serverd -addr 127.0.0.1:8080 -data data -seed
bash examples/smoke.sh
go test ./... -count=1
```

## HTTP 接口

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| POST | `/api/ingest` | 摄入（重连）转写片段，锚点不受影响 |
| GET | `/api/utterances`、`/api/utterances/{id}` | 查询句子与候选 |
| POST | `/api/utterances/{id}/candidates` | mock 生成候选（不改锚点） |
| POST | `/api/utterances/{id}/candidates/{candId}/decision` | 接受/拒绝候选 |
| POST | `/api/utterances/{id}/reassign` | 带租约与检查点的逐句改派 |
| POST | `/api/leases`、`/api/leases/{id}/release` | 获取/释放资源租约 |
| POST | `/api/checkpoints`、`/api/checkpoints/{id}/restore` | 创建/回滚检查点 |
| GET | `/api/revisions` | 修订记录（保留旧值） |
| GET | `/api/summaries` | 按说话人聚合的增量摘要 |
| GET | `/api/batches` | 候选批次：来源、处理状态、租约信息 |
