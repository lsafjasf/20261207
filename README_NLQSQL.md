# NL→SQL 可核验治理服务（仅 Go 1.24 标准库）

把中文自然语言问题转换为可编辑 SQL，并对**字段权限、聚合层级、成本估算**做同步核验；
全流程可追溯，版本与结果快照以 JSON 文件留档并保留差异。

## 运行与测试

```bash
go test ./...              # 单元测试
go run ./cmd/server -addr :8080 -data data
```

## 处理链路

`接收 → 中文解析(表/指标/维度/时间/过滤/置信度) → SQL 构建 → 本地 mock 三计划成本估算
→ 权限与聚合层级核验 → 可编辑查询与 trace 落 JSON`

## 接口

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/health` | 服务、Schema 版本与目录哈希 |
| GET | `/v1/catalog` | 当前受治理表结构与字段权限 |
| POST | `/v1/ask` | 自然语言生成，返回可编辑 SQL、计划、核验、trace |
| GET | `/v1/queries` / `/v1/queries/{id}` | 查询列表/详情 |
| PUT | `/v1/queries/{id}/sql` | 编辑 SQL 后重新计划与核验，返回差异 |
| POST | `/v1/queries/{id}/revalidate` | 按当前 Schema/权限重新核验 |
| POST | `/v1/queries/{id}/execute` | mock 执行，写结果快照并与上一版做差异 |
| POST | `/v1/permissions/change` | 改字段角色，**立即**重校验全部查询计划 |
| POST | `/v1/schema/change` | 升 Schema 版本/废弃列，旧查询标记 `stale` 失效 |

## 关键规则

- **低置信追问**：字段映射分数低于 `0.75`（含默认指标启发式）时返回
  `needs_clarification`，不自动出 SQL。
- **字段权限**：每字段声明 `roles`，调用方角色不匹配即 `denied`，逐字段记录原因。
- **聚合层级**：指标声明 `minGrain`（如毛利最低按月、成本最低按天）；查询粒度更粗即拒绝。
- **多执行计划**：本地确定性产出索引范围扫描、全表扫描、物化视图改写三套计划与成本公式，
  选总成本最低者；同一输入结果可复现。
- **Schema 失效**：目录内容哈希变化后旧查询 `stale=true`、`valid=false`，需重新生成/核验。
- **权限即时重校验**：权限变更同步重算所有查询状态并归档差异。
- **JSON 留档**：`data/queries`、`data/snapshots`、`data/traces`、`data/archive`，
  归档记录携带版本 `diff`（SQL 是否变化、字段增删、成本差、行数/计划变化）。

## 目录

- `internal/model` 领域模型与聚合层级规则
- `internal/catalog` 目录存储、版本哈希、Schema/权限变更
- `internal/nlp` 中文解析、时间窗口、置信度
- `internal/plan` SQL 构建与 mock 优化器
- `internal/verify` 字段权限与聚合层级核验
- `internal/audit` JSON 留档与版本/快照差异
- `internal/service` 编排、可追溯处理、mock 执行
- `internal/api` 标准库 `net/http` 接口
