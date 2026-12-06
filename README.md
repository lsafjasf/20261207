# ChartGuard · AI 图表口径校验台

AI 生成图表的**标题、单位、图例、时间窗口必须与查询结果严格一致**。系统用 Go 1.24
标准库服务锁定查询快照与字段口径，浏览器端通过 JSON 接口逐项读取冲突标记；人工确认
与图表版本校验通过后，才把图表投递为 JSON 文件。数据回刷只让受影响维度的标注失效，
系统**不会补造任何缺失图例**；本地 mock 回放的候选配置与争议项保留全部历史快照、
处理状态与版本。

## 运行

```bash
go test ./...
go run . -addr :8080 -state data/state.json -drop-dir data/deliveries
# 浏览器打开 http://localhost:8080
```

仅依赖 Go 标准库（含 `embed`、`net/http`、`crypto/sha256`），无第三方模块，无需构建前端。

## 核心规则

- **服务端锁定口径**：查询结果经内容哈希（SHA-256）冻结为不可变 `QuerySnapshot`，
  同内容重复锁定返回同一快照；同一 `queryId` 产生递增版本号。
- **逐项冲突**（`conflict.go`）：标题、单位、时间窗各按值比对；图例逐 series 比对：
  - `missing_legend`：查询里有、候选里没有——只报错，绝不合成；
  - `fabricated_legend`：候选里有、查询里没有——`confirmable=false`，人工也无法确认，
    必须从候选中移除；
  - `mismatch`：值或图例标签不一致。
- **人工确认**：可确认项支持 `confirmed`（接受偏差）与 `disputed`（争议保留），
  每次决策写入 `manual` 并把旧决策追加到 `history`。
- **版本校验门禁**（`workflow.go`）：存在 open/disputed/invalidated 冲突或虚构图例、
  或候选绑定的快照已不是最新版本时，校验不通过；未通过校验的候选禁止投递。
- **原子投递**：校验通过后把图表与锁定查询、冲突处置记录写入 `deliveries/<cand>-v<n>.json`，
  采用临时文件 + rename 原子落盘，成功后候选才标记 `delivered`；已投递候选不可重复投递。
- **回刷局部失效**（`refresh.go`）：新载荷生成新版本快照，按标题/单位/图例/时间窗四个
  维度的逐项哈希判断变化——只有变化维度上的冲突被 `invalidated`（或在已恢复一致时
  `resolved`），未变化维度上的人工确认原样保留；相关候选标记 `stale`，已投递文件不变。
- **mock 回放**（`mock.go` + `mockdata/`）：场景内嵌在二进制中，回放会锁定（或复用）
  快照并重建版本化候选与冲突；快照、候选、冲突、回放记录只增不删，争议历史可追溯。

## HTTP 接口

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| POST | `/api/snapshots/lock` | 锁定查询结果为不可变快照（同内容去重） |
| POST | `/api/snapshots/refresh` | 回刷查询，按维度哈希局部失效标注并生成新版本 |
| GET | `/api/snapshots` / `/api/snapshots/{id}` | 快照列表 / 快照+候选+冲突视图 |
| POST | `/api/snapshots/{id}/candidates` | 提交 AI 图表候选，返回逐项冲突 |
| GET | `/api/candidates` | 候选版本列表 |
| POST | `/api/candidates/{id}/validate` | 版本校验，返回阻断/争议/虚构图例明细 |
| POST | `/api/candidates/{id}/deliver` | 校验通过后原子写入投递 JSON 文件 |
| GET | `/api/conflicts?snapshotId=...` | 逐项冲突清单 |
| POST | `/api/conflicts/{id}/confirm` | 人工确认（confirmed/disputed） |
| GET | `/api/mockdata` | 内嵌 mock 场景列表 |
| POST | `/api/mockdata/{id}/replay` | 回放场景，保留全部历史与版本 |
| GET | `/api/replays` | 历史回放记录 |

## 代码结构

```
main.go            入口与 flag
server.go          路由与 JSON HTTP API（Go 1.22+ 方法路由）
middleware.go      访问日志
types.go           领域模型与状态常量
snapshot.go        快照锁定、内容/逐项哈希、载荷校验
conflict.go        四类逐项比对与候选版本化
workflow.go        人工确认、版本校验、原子投递
refresh.go         数据回刷与局部失效
mock.go            内嵌 mock 场景与回放
store.go           RWMutex 状态存储、序列、原子持久化
mockdata/          mock 回放场景（good + conflicted 两个候选）
web/               原生 HTML/CSS/JS 控制台（无框架、无外部依赖）
*_test.go          规则、门禁、回刷、回放与持久化测试
```

状态文件 `data/state.json` 与投递目录均可通过 flag 替换，便于多环境隔离与本地回放。
