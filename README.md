# OCR 修正传播服务（ocrfix）

Go 1.24 标准库实现的 OCR 文字修正服务，无第三方依赖。OCR 修正后，摘要、
表格、引用等下游内容可能仍来自旧识别结果；服务把版本沿文字片段传播，
在保留诊断信息的数据结果中标出受影响的下游内容，并按字符范围把修正
传播到关联内容。

### 运行

```sh
go build -o bin/ocrfix .
./bin/ocrfix -addr :8080 -data data
```

### 核心模型

- 文档由若干**文字片段（fragment）**组成，每个片段带单调递增的 `version`。
- 下游内容（`summary` 摘要 / `table` 表格 / `citation` 引用）通过一组
  **依赖 span（片段 id + rune 起止偏移）**与片段字符关联，注册时快照
  `basis_version`。
- 修正以**单字符**为单位（rune 偏移），成功后片段 `version+1`。
- 传播规则：修正一个字符时，凡是依赖 span 覆盖该偏移的下游项都被标记
  `stale=true`，并在 `changed_deps` 中累积受影响 span（诊断信息），直到
  该项被重新计算；其它片段/下游项完全不动。
- 重算只处理 `stale`（或基准版本落后）的项，已新鲜的项计入 `skipped`，
  即“只重算依赖已改字符的段落”。
- 批量修正逐项独立提交并逐项落盘：某项失败不回滚已完成项，整体返回
  `207 Multi-Status`。
- 形近字由**本地 mock**（`internal/confusable`，纯内存、对称闭包）供给，
  不访问网络；修正响应会回带该字符的候选形近字，也可单独查询。

### 接口

- `POST /documents` — 建立 OCR 文档，片段初始版本为 1。
- `GET /documents` / `GET /documents/{docID}` — 列出/读取文档。
- `POST /documents/{docID}/fragments` — 追加片段。
- `POST /documents/{docID}/corrections` — 单字符修正
  `{"fragment_id","offset","new_char","source"}`。响应含新版本号、
  `affected_downstream`（受影响下游及 `changed_deps`）、`history_duplicate`
  与 `confusable_options`。
- `POST /documents/{docID}/corrections/batch` — 批量修正；逐项给出
  `ok/error`，失败项不回滚成功项（207）。
- `POST /documents/{docID}/locks` — 锁定某偏移的当前值；冲突修正返回
  423 并写入失败重试。`GET .../locks`、`DELETE .../locks/{fragmentID}/{offset}`。
- `POST /documents/{docID}/derived` — 注册摘要/引用（`spans`）或表格
  （`columns` + `rows[].span`）。
- `GET /documents/{docID}/derived[/{derivedID}]` — 下游数据结果，内嵌
  `diagnostic`：`stale`、`changed_deps`、`basis_version`、`current_version`、
  `stale_fragment_version_diffs`。
- `POST /documents/{docID}/recompute` — 增量重算全部 stale 项；
  `POST .../derived/{derivedID}/recompute` — 重算单项。
- `GET /archive/history` — 去重后的修正历史；`GET /archive/retries` —
  去重后的失败重试。
- `GET /confusable/{char}` — 本地 mock 形近字候选。
- `GET /healthz` — 健康检查。

### 去重留档（JSON）

所有写操作以“临时文件 + 原子 rename”落盘，目录布局：

- `data/documents/<docID>.json` — 片段（含版本、文本）与下游项
  （含基准版本、stale 诊断、重算次数、表格单元格 span 映射）。
- `data/archive/correction_history.json` — 修正历史；相同
  `(fragment, offset, old, new)` 合并为一条，仅累加 `occurrences` 并更新
  `last_at`。
- `data/archive/locks.json` — 锁定值（键 `fragmentID#offset`）。
- `data/archive/failed_retries.json` — 失败重试；相同
  `(fragment, offset, old, new, reason)` 合并，累加 `retries`。

### 代码结构

- `internal/domain` — 领域模型与 JSON 结构。
- `internal/confusable` — 本地形近字 mock。
- `internal/store` — JSON 原子持久化。
- `internal/engine` — 修正、版本传播、stale 诊断、增量重算、锁定、去重归档。
- `internal/httpapi` — Go 1.22+ 方法路由的 HTTP 层（1.24 工具链）。

### 测试

```sh
go test -race -count=1 ./...
```
