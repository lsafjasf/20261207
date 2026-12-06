# 20261207

Repository initialized for 20261207.

## memshield — 记忆字段脱敏与审计服务

仅依赖 Go 1.24 标准库的服务：记忆内容出现在日志或调试界面时按**字段类型**和
**调用者授权级别**执行遮蔽；脱敏失败与使用行为在 JSON 文件中留档；删除记忆后
日志只保留不可逆哈希、处理状态与版本，关联永久失效。

### 安全模型

- **按字段遮蔽**：`email`、`phone`、`name`、`idcard`、`address`、`text` 各有
独立规则；未知字段按通用文本全量遮蔽。
- **按调用者遮蔽**：`anonymous` / `support` / `admin` 三级，级别越高可见结构
字符越多，但任何级别都拿不到完整原始值。调用者经 `X-Caller` 令牌解析，未知
令牌降级为 `anonymous`；每次响应都回显 `caller` 与 `level`，输出可追溯。
- **不可逆哈希**：关联哈希为 HMAC-SHA256，密钥由进程级 server secret 与每条
记忆的随机 per-memory key 派生。HMAC 单向，调试人员无法反查敏感值。
- **删除即失联**：删除记忆时先擦除 per-memory key 再删除记录，并扫描重写所有
JSON 留档——清除调用者与字段内容，保留哈希（已无法重新派生）、`status` 与
`version`，从而保留失败记录与处理轨迹但关联失效。
- **脱敏失败留档**：失败时原始值绝不入文件，只记录字段名、类型、原因和该值的
不可逆 `value_hash`，状态为 `masking_failed`。

### JSON 留档文件（`-data` 目录）

- `secure_log.json`：安全日志，只含脱敏后的字段视图、失败元数据与关联哈希。
- `usage_audit.json`：调用者使用审计（动作、级别、哈希、版本、状态）。
- `mask_failures.json`：脱敏失败记录（字段元数据、`value_hash`、版本、状态）。

写入采用临时文件 + 原子 rename，崩溃不会产生半截 JSON。

### 运行

```bash
go test ./...                         # 单元与端到端测试
go run ./cmd/mock -keep -dir ./mock   # 本地 mock：模拟敏感日志生成并演示删除
go run ./cmd/memshield -addr :8080 -data ./data
```

### HTTP 接口

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| POST | `/v1/memories` | 创建记忆，返回脱敏视图与关联哈希 |
| GET | `/v1/memories/{id}` | 按调用者级别查询脱敏内容 |
| GET | `/v1/debug/memories/{id}` | 调试界面，同样只返回脱敏内容 |
| PUT | `/v1/memories/{id}` | 更新字段，版本号递增 |
| DELETE | `/v1/memories/{id}` | 删除记忆、擦除密钥并扫描留档 |
| GET | `/v1/audit/usage` | 查看使用审计 |
| GET | `/v1/audit/failures` | 查看脱敏失败记录 |
| GET | `/v1/debug/log` | 查看安全日志 |
| POST | `/v1/mock/sensitive-logs` | 本地 mock：模拟上游产生敏感日志 |

请求示例：

```bash
curl -X POST localhost:8080/v1/memories -H 'X-Caller: support-1' \
  -H 'Content-Type: application/json' \
  -d '{"fields":[{"name":"email","value":"alice@example.com"}]}'
```

### 代码结构

- `internal/mask`：字段分类、三级授权与遮蔽规则、调用者目录。
- `internal/correl`：HMAC-SHA256 关联哈希、per-memory 密钥生成与擦除。
- `internal/memory`：并发安全的内存存储，版本管理与删除擦除。
- `internal/audit`：JSON 原子写入、使用审计与脱敏失败留档、删除扫描。
- `internal/logx`：安全日志，只接受脱敏值与哈希。
- `internal/service`：HTTP 路由与请求编排。
- `cmd/memshield`、`cmd/mock`：服务入口与本地 mock 入口。
