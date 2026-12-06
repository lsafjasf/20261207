# wbgraph · 白板照片转可编辑节点图

Go 1.24 标准库实现（无第三方依赖）的本地服务：识别白板照片中的节点文字
区域与带方向的连线，生成可拖动、可修正依赖、逐步确认的节点图，并把
原始坐标、识别版本、人工变更全部留档到权限受控的 JSON 文件。

## 能力对照

| 需求 | 实现 |
| --- | --- |
| 识别连线方向与文字区域 | `internal/extract` 本地 mock，输出节点 BBox、文字区域、连线锚点与方向置信度 |
| 可逐步确认的控制入口 | 节点/连线均有 `pending / confirmed / rejected` 生命周期，侧栏逐项操作 |
| 拖动节点、修正依赖 | SVG 拖拽调用 `PATCH .../nodes`；连线起终点用 `PATCH .../edges` 修正 |
| 原坐标 / 识别版本 / 人工变更留档 | 节点保留 `original`、每次识别记录 `version` 与 `observations`、移动写入 `changes`、所有写操作进 `audit` |
| 重新拍摄不覆盖已确认节点 | `graph.Merge` 对 confirmed 对象只追加观察记录，列入 `preserved`，不改标签/坐标/状态 |
| 循环或悬空连线显式提示 | `graph.Validate` 输出 `cycle` / `dangling_edge` / `stale_node` 告警，UI 顶部红/黄条展示 |
| 本地 mock 标签候选 | 提取结果带 `candidates`，侧栏可一键采用；同图字节哈希决定结果，可复现 |
| 无法判定的连线保持待确认 | `undeterminable=true` 的连线强制 `pending`，保留运行编号、处理状态与差异范围 `diff`，修正方向前禁止确认 |
| 按当前权限留档 | 请求头 `X-User-Role` / `X-User-Name` 做 RBAC，审计条目记录角色，JSON 文件以 `0600` 写入 |

## 角色权限

| 动作 | viewer | editor | reviewer | owner |
| --- | --- | --- | --- | --- |
| 查看 | ✓ | ✓ | ✓ | ✓ |
| 建板 / 提取 / 拖动 / 改名 / 修正连线 | – | ✓ | – | ✓ |
| 确认 / 驳回 | – | – | ✓ | ✓ |
| 删除白板 | – | – | – | ✓ |

## 运行

```bash
cd whiteboard-graph
go run ./cmd/wbgraph -addr :8080 -data data -web web
# 浏览器打开 http://localhost:8080
```

所有请求需带身份头，例如 `-H 'X-User-Role: editor' -H 'X-User-Name: alice'`。

## 主要 API

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| POST | `/api/boards` | 新建白板 `{"name":"..."}` |
| GET | `/api/boards` / `/api/boards/{id}` | 列表 / 详情 |
| POST | `/api/boards/{id}/extract` | multipart 字段 `image`，可选 `detections`（注入 mock 结果，便于测试） |
| PATCH | `/api/boards/{id}/nodes/{nodeId}` | `{"op":"move","position":{...}}` 或 `{"op":"relabel","label":"..."}` |
| PATCH | `/api/boards/{id}/edges/{edgeId}` | `{"from":"node-1","to":"node-2"}` 修正方向 |
| POST | `/api/boards/{id}/nodes/{objId}/status` | `{"status":"confirmed"|"rejected"}`（edges 同理） |
| DELETE | `/api/boards/{id}` | owner 删除 |

## 留档结构

`data/<board-id>.json`（0600）保存完整聚合：`runs`（递增运行编号、识别
版本、图片 SHA-256、新增/更新/受保护清单）、`nodes`（原坐标、观察历史、
人工移动记录）、`edges`（方向置信度、待确认标记、差异范围 `diff`）、
`warnings` 与 `audit`。

## 测试

```bash
go test ./...
go vet ./...
```
