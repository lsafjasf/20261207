# 20261207

## 偏好服务（Go 1.24 标准库）

仅依赖 Go 标准库的语言、时区、称呼偏好服务。覆盖偏好排序解析、冲突与旧偏好
JSON 归档、按状态推进且可锁定的任务接口，以及本地 mock 的区域差异表达。

### 排序规则

同一用户、同一偏好维度的候选记录按以下顺序从强到弱排序：

1. 长期记录优先于会话临时选择 —— 会话选择永远不能覆盖长期设置。
2. 来源优先级：`explicit`（显式设置）> `recent`（近期使用）> `session`。
3. 适用范围：`user` > `app` > `group` > `global`，越窄越优先。
4. 同来源同范围时，`updatedAt` 越新越优先，再以 ID 保证确定性。

### 冲突与归档

- 会话临时选择与长期设置冲突时返回 `409`，长期值不变，冲突写入 JSON 归档。
- 同身份记录被新值取代时，旧记录连同 `oldValue/newValue` 差异一起归档。
- 归档文件（默认 `data/archive.json`）保留每条记录的运行编号 `run`、
  处理状态版本 `version`，并采用临时文件 + 重命名的原子写入。
- 即使写入被拒绝，`run` 与 `version` 也单调递增，不复用编号。

### 任务状态机

状态流转：`pending -> running -> succeeded | failed | canceled`，
`failed/canceled` 可回到 `pending`。非法流转返回 `409`；锁定后推进返回
`423`，每次流转写入带 `run/version` 的历史记录。

### 区域差异表达

区域表达从本地 mock 文件 `mock/regions.json` 读取（无网络访问），
本地化接口据此输出问候语、称呼与日期格式。

### HTTP 接口

- `POST /preferences` 写入一条偏好（会话冲突返回 409）
- `GET /preferences/{userId}` 三维度排序结果与冲突
- `GET /preferences/{userId}/localized?region=zh-CN` 本地化视图
- `POST /tasks`、`GET /tasks`、`GET /tasks/{id}`
- `POST /tasks/{id}/advance`、`/lock`、`/unlock`
- `GET /regions`、`GET /healthz`

### 运行与测试

```sh
go run ./cmd/preferences -addr :8080 -archive data/archive.json -regions mock/regions.json
go test ./...          # 单元与 HTTP 测试
go test -race ./...    # 竞态检测
```

### 代码结构

- `internal/prefservice` 领域类型、排序解析、管理器、归档、HTTP 处理器
- `internal/taskflow` 任务状态机与锁定
- `internal/region` 本地区域表达 mock 加载
- `mock/regions.json` 区域差异数据
- `cmd/preferences` 服务入口
