# 20261207

Repository initialized for 20261207.

## pdfremap — PDF 替换页面后的引用重定位服务

Go 1.24、仅标准库实现。替换 PDF 页面后，旧页码、脚注与引用的位置会发生
变化；本服务为页面和段落建立内容指纹与锚点映射，按版本对比新旧位置，并把
无法映射的引用和需要人工确认的锚点复用持久化到 JSON。

### 核心规则

- **内容指纹匹配**：页面与段落均用 SHA-256 内容指纹匹配，不依赖页码顺序；
  页面重排只产生 `pageMoves`，锚点保持稳定。
- **引用重定位**：`page` / `footnote` / `citation` 三类引用按目标锚点重新
  计算位置与标签（页码、页内脚注序号、引用序号）。
- **无法映射保留旧值**：目标段落在新版本消失时，引用保留旧标签并写入
  `unmapped_reference` 人工审核条目，状态为 `unmapped`。
- **删除页面结论失效**：被删除页面绑定的结论进入
  `invalidatedConclusions`，原因固定为 `page_deleted`。
- **新增页不占用旧锚点**：新内容一律由全局单调分配器分配新锚点；仅当旧
  锚点对应的内容已不存在、且新内容显式请求复用时，生成 `anchor_reuse`
  条目并保持 `pending`，人工 `approved` 后才继承旧锚点，引用标记为
  `confirmed_keep`，来源、处理状态与调用方一并保留在 JSON 中。
- **JSON 持久化**：审核队列原子写入 `reviews.json`，服务重启后自动恢复
  人工决定；重复对比按确定性 reviewId 幂等更新，不产生重复条目。

### 目录

- `model.go` 领域模型与状态常量
- `fingerprint.go` 内容指纹与全局 ID 分配器
- `mapper.go` `paragraphs.go` `references.go` `conclusions.go` 纯函数映射引擎
- `service.go` `service_compare.go` `reviewkey.go` 带锁的版本化服务接口
- `httpserver.go` 版本化 `v1` HTTP API
- `mock/` 本地 mock：基础版、插入版、重排版、删除版、替换版
- `cmd/pdfremap` `demo` 与 `serve` 两个命令

### 运行

```bash
go test ./... -race          # 单元与集成测试
go run ./cmd/pdfremap demo   # 跑全部 mock 场景，输出到 ./data
go run ./cmd/pdfremap serve  # 启动 v1 HTTP API，默认 :8080
```

### v1 HTTP 接口

- `PUT  /v1/documents/{docId}/versions/{versionId}` 注册版本
- `GET  /v1/documents/{docId}/versions/{versionId}` 读取版本
- `POST /v1/documents/{docId}/compare/{from}/{to}` 对比版本并生成报告
- `GET  /v1/documents/{docId}/reports/{from}/{to}` 读取历史报告
- `GET  /v1/reviews` 列出人工审核条目
- `POST /v1/reviews/{reviewId}/confirm` 提交 `approved` / `rejected` 决定
