# 20261207

Repository initialized for 20261207.

## reviewd — 代码审查规则建议服务

基于 Go 1.24 标准库（无第三方依赖）的代码审查规则服务。规则建议必须基于真实缺陷，
并通过误报预算防止误报无限累积。

### 核心行为

- **影子观察**：新规则样本不足时处于 `shadow` 状态，扫描结果仅记录不发布；
  确认的真实缺陷样本达到 `min_samples` 后才允许启用（`active`）。
- **误报上限**：误报数超过 `max_false_positives` 后规则自动转为 `suspended`，
  不再产生新评论，防止误报无限累积。
- **版本关联**：评论、修复与规则版本互相关联；评论创建时固定 `rule_version`，
  规则回滚后已处理评论保留原版本。
- **更新重跑**：规则更新生成新版本，并为该规则评论过的仓库创建重跑任务。
- **可复核查询**：评论查询会写入审计记录，包含查询证据与受影响仓库。
- **JSON 持久化**：规则启用历史与忽略理由保存在 JSON 文件中，原子写入并
  保留文件当前权限（新文件默认 0600）。
- **本地 mock**：审查意见由本地 mock 审查器构造，无外部调用，行为可复现。

### 运行

```sh
go run ./cmd/reviewd -addr :8080 -data reviewd.json
```

### API 概览

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| POST | `/rules` | 创建规则（初始为 shadow） |
| GET | `/rules/{id}` | 查看规则、启用历史与忽略理由 |
| POST | `/rules/{id}/enable` | 启用规则（样本不足返回 409） |
| POST | `/rules/{id}/update` | 更新规则（新版本 + 触发重跑） |
| POST | `/rules/{id}/rollback` | 回滚到指定版本 |
| POST | `/rules/{id}/ignore` | 记录忽略理由 |
| POST | `/scan` | 提交代码扫描，生成评论 |
| GET | `/comments?rule_id=&repo=` | 查询评论（写审计记录） |
| POST | `/comments/{id}/feedback` | 反馈确认/误报 |
| POST | `/comments/{id}/fix` | 关联修复 |
| GET | `/audit` | 查看审计记录 |
| GET | `/reruns` | 查看重跑任务 |

### 测试

```sh
go test ./...
```
