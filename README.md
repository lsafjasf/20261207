# 20261207

Repository initialized for 20261207.

## 跨语言偏好记忆服务 (prefmem)

Go 1.24 标准库实现的跨语言偏好记忆服务。跨语言对话里，相似偏好可能并非
同一事实，因此低置信翻译只生成候选，人工确认后才合并进记忆。

### 运行

```sh
go run .                # 监听 :8080，存储 data/store.json
go test ./...           # 运行测试
```

环境变量：`PREFMEM_ADDR`（监听地址）、`PREFMEM_STORE`（JSON 存储路径）、
`PREFMEM_ADMIN_TOKEN`（对照语义入口的权限令牌，默认 `dev-admin-token`）。

### 接口

- `POST /memories` — 创建记忆，保留原句、来源语言和确认时间；从本地 mock
  取得多语言同义表达，高置信（≥0.8）直接合并为译法版本，低置信只生成候选。
- `GET /memories` / `GET /candidates` / `GET /conflicts` / `GET /receipts` — 查询。
- `POST /candidates/{id}/confirm` / `POST /candidates/{id}/reject` — 人工确认
  或拒绝低置信候选，确认后才合并进记忆。
- `PUT /translations/{id}` — 旧译法变化：版本号递增并重新计算引用，
  语义不再等价的组合会记录冲突。
- `GET /compare?a={memID}&b={memID}` — 带权限的服务入口（需请求头
  `X-Admin-Token`），对照两条记忆的语义，判定同一事实或相似但不同的偏好。

翻译版本、冲突记录连同回执一起持久化到 JSON 文件（临时文件 + rename 原子写）。
