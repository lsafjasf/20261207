# mutriage

变异测试分诊服务。Go 1.24、仅标准库，无任何第三方依赖。

## 解决的问题

测试覆盖率数字很高，仍可能漏掉关键断言：某行被执行不等于其行为被断言。
本服务结合变更代码与变异结果定位薄弱区域，对未杀死的变异建立可复核的
回传记录，并把通过校验的忽略理由与测试版本归档到 JSON。

## 核心原则

- 超时与真实通过严格分开：只有出现真实 `fail` 才算杀死变异；
  仅 `timeout` 记为 `timeout_only`，不计入杀死。
- 断言结果全部来自本地 mock（`internal/mockassert`），不执行外部进程，
  mock 缺数据时直接报错，绝不伪造通过。
- 历史覆盖率不能替代当前验证：覆盖率快照与未覆盖路径按文件版本隔离，
  新版本不覆盖旧版本，每条未覆盖路径保留历史快照 ID、运行编号与处理状态。
- 忽略必须同时给出非空理由与匹配最新运行的测试版本，校验通过后才能归档。
- 所有 JSON 经临时文件 + rename 原子写入（`state.json`、`triage-archive.json`）。

## 架构

| 包 | 职责 |
| --- | --- |
| `domain` | 领域类型、变异判定 `VerdictFromResults`、薄弱度评分 |
| `internal/mockassert` | 本地 mock 断言结果来源，保留 pass/fail/timeout |
| `internal/changes` | 按文件版本登记变更行区间 |
| `internal/mutation` | 变异体登记、结合 mock 执行、判定与历史 |
| `internal/runregistry` | 单调递增运行编号，绑定测试版本 |
| `internal/coverage` | 按文件版本保存覆盖率历史快照、派生未覆盖区间 |
| `internal/uncovered` | 未覆盖路径条目（版本隔离 + 快照 ID + 状态） |
| `internal/triage` | 未杀死变异的可复核分诊记录与状态机 |
| `internal/weakarea` | 结合变更与变异结果定位薄弱区域并排序 |
| `internal/jsonstore` | 原子 JSON 读写 |
| `internal/service` | 门面，串联子系统并负责持久化与归档 |
| `internal/httpapi` | `net/http` 控制入口（Go 1.22+ 方法路由） |
| `internal/seed` | 确定性演示数据，覆盖存活/杀死/仅超时/版本演进 |
| `cmd/serverd` | HTTP 服务，含状态恢复与优雅关闭 |
| `cmd/demo` | 离线跑通完整分诊与归档流程 |

## 变异判定

`domain.VerdictFromResults` 依据逐测试真实结果判定：

- 任一 `fail` → `killed`
- 只有 `timeout`（可伴随 `pass`）→ `timeout_only`
- 全部 `pass` → `survived`
- 无结果 → `not_run`

薄弱度评分 = `0.7 * 变异存活率（含仅超时） + 0.3 * 覆盖率缺口`，
因此即使覆盖率 100%，存活变异仍会把文件标为薄弱。

## 运行

```bash
go test ./... -count=1
go run ./cmd/demo
go run ./cmd/serverd -addr 127.0.0.1:8080 -data data -seed
bash examples/smoke.sh
```

## HTTP 接口

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/health` | 健康检查 |
| POST/GET | `/api/changes` | 登记/列出变更 |
| POST/GET | `/api/mutants` | 登记/列出变异体 |
| GET | `/api/mutants/{id}/history` | 变异历次执行结果 |
| POST | `/api/runs` | 以测试版本开始一次运行 |
| GET | `/api/runs/latest` | 最近运行编号与版本 |
| POST | `/api/runs/{number}/all` | 运行全部有 mock 数据的变异体 |
| POST | `/api/runs/{number}/mutants` | 运行单个变异体 |
| POST | `/api/coverage` | 记录覆盖率并派生未覆盖路径 |
| GET | `/api/coverage?path&version` | 某文件版本覆盖率历史 |
| GET | `/api/uncovered` | 未覆盖路径，可按文件版本过滤 |
| POST | `/api/uncovered/{id}/state` | 更新未覆盖路径处理状态 |
| GET | `/api/weak-areas` | 薄弱区域定位报告（降序） |
| POST | `/api/triage/{mutantId}/open` | 为未杀死变异建立分诊记录 |
| GET | `/api/triage`、`/api/triage/{mutantId}` | 分诊记录列表/详情 |
| POST | `/api/triage/{mutantId}/ignore` | 校验理由+测试版本后忽略 |
| POST | `/api/triage/{mutantId}/fix`、`/accept` | 标记已修复/确认接受 |
| POST | `/api/triage/{mutantId}/archive` | 归档忽略记录到 JSON |
| GET | `/api/archive` | 读取归档文件 |

## 数据文件

- `state.json`：运行、变更、变异、逐测试结果、覆盖率快照、未覆盖路径、
  分诊记录的整体状态，可用于重启恢复。
- `triage-archive.json`：仅存放校验通过并归档的忽略记录，append 保留历史，
  每条记录含完整状态流转事件，便于复核。
