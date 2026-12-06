# 20261207

Repository initialized for 20261207.

## 长期记忆事实服务（Go 1.24，仅标准库）

长期记忆中的事实可能只在某个时间段成立。本服务维护事实的生效期、
失效期与替代关系，按批次返回当前有效版本；过期判断与使用记录保留
旧值后落到 JSON 文件。

### 运行

```sh
go run . -addr :8080 -data data            # 真实时钟
go run . -addr :8080 -data data -mock-clock  # 本地 mock 时钟，可回放时间冲突
go test ./...
```

### 接口

- `POST /facts` 写入事实 `{key, value, valid_from, valid_to?}`；同 key 新事实
  自动替代旧事实（截断旧事实失效期、旧值保留），只让引用旧事实的回答过期，
  历史回答保留当时快照；回溯性生效期会记录时间冲突。
- `POST /facts/batch` 按批次返回各 key 当前有效版本 `{keys: [...]}`；
  过期事实不会进入结果，也不会进入新回答上下文。
- `POST /answers` 用当前有效事实生成回答快照 `{question, keys}`。
- `POST /answers/{id}/verify` 核对回答快照与当前版本，失败记录含双方版本号。
- `GET /facts` / `GET /answers` / `GET /answers/{id}` / `GET /failures` / `GET /conflicts`。
- `POST /clock`（仅 `-mock-clock`）`{now: RFC3339}` 或 `{advance: 1h}` 回放时间。

### 持久化

`-data` 目录下原子写入 `facts.json`、`answers.json`、`failures.json`、
`conflicts.json`，重启后自动恢复。
