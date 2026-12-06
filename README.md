# Schema 兼容矩阵服务

仅使用 Go 1.24 标准库实现的 Schema 兼容分析与查询服务。服务读取契约和请求
观测夹具，生成 V1→V2 字段映射，按客户端版本输出风险、运行证据与失败客户端，
并把迁移快照、回退点去重后留存为 JSON。

## 能力与需求映射

- 兼容矩阵同时覆盖 `legacy_request`、`new_contract`、`missing_enum` 三类观测。
- 字段映射由契约生成：路径重命名/嵌套、epoch 毫秒转 RFC 3339、枚举映射、新契约独有字段。
- 每个版本结果包含 `risk_level`、`status`、`failure_client_ids` 和运行证据。
- 失败客户端会聚合到版本行和 `GET /v1/failures`，并保留请求 ID、问题与证据。
- 未知枚举进入 `quarantined`，不会写入目标字段，也不会替换成默认值。
- 本地 mock 按请求 ID 回放历史响应，证据中记录响应字节数和 SHA-256。
- 旧客户端样本少于门槛时，闸门返回 `defer_forced_switch`；没有旧客户端样本也暂缓。
- 迁移快照与回退点使用稳定去重键，重复执行不会追加重复记录。

## 运行

环境要求：Go 1.24 或更高；`go.mod` 中声明 `go 1.24.0`，无第三方依赖。

```bash
# 生成兼容矩阵、迁移快照和回退点
go run ./cmd/schemamatrix run -fixtures fixtures -out artifacts/schema-compat

# 启动查询服务
go run ./cmd/schemamatrix serve -fixtures fixtures -addr 127.0.0.1:8080
```

也可使用环境变量 `SCHEMAMATRIX_FIXTURES`、`SCHEMAMATRIX_OUT`、
`SCHEMAMATRIX_ADDR`。`run` 连续执行两次时，`migration-snapshots.json` 与
`rollback-points.json` 中仍各自只有一条相同记录。

## HTTP 查询

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/healthz` | 健康检查与运行 ID |
| GET | `/v1/report` | 完整报告 |
| GET | `/v1/compatibility` | 全部版本矩阵；`?version=1.2.0` 可过滤 |
| GET | `/v1/compatibility/{version}` | 按版本返回风险、状态、失败客户端和证据 |
| GET | `/v1/failures` | 失败客户端、阻断客户端及运行证据 |
| GET | `/v1/gate` | 强制切换闸门结论与原因 |
| GET | `/v1/mappings` | 生成的字段映射 |
| GET | `/v1/history/{requestID}` | 本地 mock 历史响应，附记录时间与 SHA-256 |

示例：

```bash
curl -s localhost:8080/v1/compatibility/1.2.0 | jq
curl -s localhost:8080/v1/failures | jq
curl -s localhost:8080/v1/gate | jq
```

`/v1/compatibility/1.2.0` 返回 `risk_level=medium`、
`status=insufficient_samples`，并包含 `EV-CELL-SAMPLE-1.2.0`、
`EV-CHECK-*` 与 `EV-HIST-*` 证据。`/v1/failures` 定位
`client-legacy-enum` 和 `client-enum-probe` 两个未知枚举失败客户端。

## 产物

`run` 写入 `artifacts/schema-compat/`：

- `compatibility-matrix.json`：版本矩阵、字段映射、汇总、闸门和证据。
- `migration-snapshots.json`：按稳定 `dedupe_key` 去重后的迁移快照。
- `rollback-points.json`：按稳定 `dedupe_key` 去重后的回退点，引用快照 ID。

JSON 文件采用临时文件、`fsync`、原子 `rename` 写入。已存在重复记录会在下一次
保存时合并，返回记录 ID 与去重键由规范化 payload 的 SHA-256 决定，与输出目录
和运行时间无关。

## 规则

- 来源枚举先按来源契约校验，再执行 `enum_map`；未登记值标记为 `unknown_enum`。
- 映射后的目标枚举再次校验；失败字段从 `normalized.fields` 中移除。
- 未知值保存在 `quarantined`，问题动作是 `quarantine_unknown_enum`。
- 强制切换只检查 `event.request.v1` 旧客户端；样本门槛默认 3 条。
- 任一旧客户端存在未知枚举或样本不足时，整体返回 `defer_forced_switch`。

## 目录结构

```text
cmd/schemamatrix/     命令行与服务入口
internal/analyzer/    映射生成、枚举校验、版本矩阵、闸门
internal/mockhistory/ 本地历史响应 mock
internal/httpapi/     标准库 HTTP 查询接口
internal/persist/     去重与原子 JSON 留存
fixtures/             契约与请求观测
```

## 验证

```bash
go test ./...
go test -race ./...
go run ./cmd/schemamatrix run
```

测试覆盖矩阵三类型、字段映射数量、未知枚举隔离、样本不足暂缓、版本证据、
失败客户端定位、本地 mock 历史响应、快照/回退点幂等去重及 HTTP 查询。
