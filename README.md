# docflow — 扫描文档版面分析服务

Go 1.24 标准库实现（无第三方依赖）的 HTTP 服务，处理扫描文档时把
**版式（layout）、表格（table）、脚注（footnote）分别提取后再合并**，
维护页面块坐标与阅读顺序，并支持人工确认、重解析与结果锁定。

## 领域模型

- `Document`：一份扫描来源，经历 `layout → extract → merge → review → locked` 流程。
- `Block`：页面元素，带 `BBox`（原图坐标）、`Order`（阅读顺序）、`ColumnID`、
  `TableID`、分析 `Version` 以及 `Refs`（脚注锚点、跨页表格续接引用）。
- `Column`：页面分栏几何信息；分栏顺序修正时块与引用坐标随分栏一起移动。
- `Confirm`：人工确认记录；重解析时已确认区块整体保留。
- `LockResult`：锁定快照，保留锁定时刻的分析版本、原图位置、结果位置与块数量。

## 关键规则

- **分别提取再合并**：`/extract` 按 `layout|table|footnote` 独立运行，
  `/merge` 校验三类结果齐全后合并并重算阅读顺序（按页 → 纵向 → 分栏从左到右）。
- **流程门禁**：分栏与表格调整只允许在 `merge/review` 阶段；锁定后拒绝结构调整。
- **重解析只替换未确认区块**：已确认区块的文本、坐标、版本保持不变；
  未确认区块替换为新分析结果，跨页表格沿用同一 `tableId` 保持关联。
- **锁定保留旧值**：锁定后再重解析，实时 `analysisVersion` 前进，
  `locked` 内的版本、原图位置、结果位置保持旧值。
- **分栏顺序修正**：交换分栏物理位置，块坐标、脚注锚点的 `sourceBBox/targetBBox`
  随被引用块所在分栏同步平移，随后重算阅读顺序。
- **核对来源与权限**：变更接口必须携带 `X-Source` 且与文档来源一致并在允许清单内；
  `Authorization: Bearer <token>` 区分角色权限。
- **JSON 落盘**：每次变更以临时文件 + 原子 rename 写入 `DOCFLOW_DATA/<id>.json`，
  服务启动时自动加载。

## 角色与令牌

| 令牌 | 角色 | 权限 |
| --- | --- | --- |
| `token-editor` | editor | read/write/confirm/reparse/lock/advance |
| `token-reviewer` | reviewer | read/confirm/advance |
| `token-viewer` | viewer | read |

允许的来源（allow-list）：`mock://complex-layout`、`scan://batch-2026-12`。

## 运行

```bash
go run ./cmd/docflow
# 可选环境变量
DOCFLOW_ADDR=:8080 DOCFLOW_DATA=data go run ./cmd/docflow
```

## 接口示例

```bash
AUTH='Authorization: Bearer token-editor'
SRC='X-Source: mock://complex-layout'

# 1. 建文档
curl -X POST localhost:8080/v1/documents -H "$AUTH" -d '{"source":"mock://complex-layout"}'

# 2. 三类分别提取
for kind in layout table footnote; do
  curl -X POST localhost:8080/v1/documents/<id>/extract -H "$AUTH" -H "$SRC" \
    -H 'Content-Type: application/json' -d "{\"kind\":\"$kind\"}"
done

# 3. 合并并推进到 review
curl -X POST localhost:8080/v1/documents/<id>/merge  -H "$AUTH" -H "$SRC"
curl -X POST localhost:8080/v1/documents/<id>/advance -H "$AUTH" -H "$SRC"

# 4. 修正第 1 页分栏顺序（右栏调到左侧）
curl -X POST localhost:8080/v1/documents/<id>/columns/reorder -H "$AUTH" -H "$SRC" \
    -H 'Content-Type: application/json' \
    -d '{"page":1,"columns":["<id>-p1-c2","<id>-p1-c1"]}'

# 5. 确认区块、重解析
curl -X POST localhost:8080/v1/documents/<id>/confirm -H "$AUTH" -H "$SRC" \
    -H 'Content-Type: application/json' -d '{"blockId":"<id>-b-l1"}'
curl -X POST localhost:8080/v1/documents/<id>/reparse -H "$AUTH" -H "$SRC"

# 6. 关联跨页表格、锁定结果
curl -X POST localhost:8080/v1/documents/<id>/tables/link -H "$AUTH" -H "$SRC" \
    -H 'Content-Type: application/json' \
    -d '{"firstBlockId":"<id>-t-part1","secondBlockId":"<id>-t-part2"}'
curl -X POST localhost:8080/v1/documents/<id>/lock -H "$AUTH" -H "$SRC"
```

## 测试

```bash
go test ./...
go vet ./...
```

测试覆盖阅读顺序、分栏与引用坐标同步、确认后重解析、跨页表格关联、
锁定旧值保留、权限与来源校验、流程门禁以及 JSON 持久化与重启恢复。

## 目录结构

```
cmd/docflow/main.go          程序入口
internal/docflow/model.go    领域模型
internal/docflow/mock.go     本地复杂版面 mock（双栏/跨页表格/脚注）
internal/docflow/pipeline.go 三类提取、合并、阅读顺序
internal/docflow/reparse.go  确认与重解析
internal/docflow/adjust.go   分栏修正、表格关联、锁定
internal/docflow/service.go  流程推进、鉴权、来源校验
internal/docflow/server.go   HTTP 路由与 JSON 编解码
internal/docflow/store.go    内存索引 + 原子 JSON 落盘
```
