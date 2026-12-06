# 20261207

Repository initialized for 20261207.

## 演示稿批注局部更新服务

仅使用 Go 1.24 标准库（`net/http` + JSON 文件持久化，无第三方依赖）实现。
已有演示稿收到新批注后做局部更新，不整份重生成。

### 核心能力

- 按 `deckId / pageId / boxId + evidenceId + evidenceVersion` 定位变更，补丁只写目标文本框文本。
- 受理入口带阶段状态：`received → ingested → accepted | rejected`，证据撤回时进入 `invalid`。
- 人工排版保护：`manual` 文本框只更新 `content`，`layout/style` 原样保留。
- 证据撤回：证据置为 `withdrawn`，依赖它的页面置 `invalid`，未决批注置 `invalid` 并释放租约。
- 多语言批注从本地 mock JSON 读取（`i18n` 按语言选择，也支持 `Accept-Language`）。
- 拒绝后从受理前整页快照恢复，同时核对阶段状态与资源租约。
- JSON 文件留存：批注、证据、旧版页面快照、回退点、租约各一张表，临时文件 + rename 原子写入。
- 资源租约：受理时按页面加租约，接受/拒绝时校验持有人与有效期后释放。

### 目录

- `internal/domain`：领域模型与阶段/状态枚举。
- `internal/store`：JSON 文件存储（按表分文件、读写锁、原子写）。
- `internal/service`：受理、接受、拒绝、证据撤回、租约、种子加载。
- `internal/httpapi`：标准库 `ServeMux` 路由与错误码映射。
- `testdata/seed`：初始演示稿与证据；`testdata/mock/annotations.json`：多语言批注 mock。
- `data/`：运行期生成的 JSON 留存（已 gitignore）。

### 运行

```bash
go run ./cmd/server -addr :8080 -data data
```

### 接口

- `POST /v1/annotations/ingest`：受理本地 mock 批注，body `{"mockFile":"...","index":0,"lang":"zh"}`。
- `POST /v1/annotations/{id}/accept`：接受并应用局部补丁。
- `POST /v1/annotations/{id}/reject`：拒绝并恢复快照，body 可选 `{"reason":"..."}`。
- `POST /v1/evidence/{id}/withdraw`：撤回证据并失效关联页面/批注。
- `GET /v1/decks`、`GET /v1/decks/{id}`：演示稿与页面状态。
- `GET /v1/annotations`、`GET /v1/annotations/{id}`：批注与阶段事件流。
- `GET /v1/evidence`、`GET /v1/snapshots`、`GET /v1/rollback-points`、`GET /v1/leases`：留存与租约审计。

### 测试

```bash
go test ./...
```
