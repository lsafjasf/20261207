# 跨智能体交接清单与记忆授权服务

使用 Go 1.24 标准库实现的本地 HTTP 服务。它在跨智能体委派前裁剪出新执行者可访问的记忆与期限，支持管理接口逐项确认；授权记录、任务租约、运行编号和哈希链历史快照全部持久化到 JSON 文件。交接失败或任务结束后回收权限，旧代理与新代理都不能继续召回；内置确定性 mock 覆盖越权请求、运行编号伪造和超期租约。

## 快速开始

```sh
go test ./... -count=1
go test -race ./... -count=1
go vet ./...

# 启动 HTTP 服务，首次启动会写入确定性 mock 种子数据
go run . --addr 127.0.0.1:8080 --data-dir ./data

# 运行独立 mock 攻击/生命周期剧本，输出完整 JSON 报告
go run ./cmd/demo --data-dir ./data/mock-demo
```

服务只依赖 Go 标准库；`go.mod` 声明 `go 1.24`，没有第三方模块。

## 核心流程

1. `POST /api/v1/handoffs/preview`：按任务、代理状态、记忆状态、保留期限和受限分类裁剪清单，返回可访问记忆、截止时间、建议租约到期时间和被排除项及原因。
2. `POST /api/v1/handoffs`：正式创建交接单，分配单调递增的运行编号 `runNumber`，保存清单、排除原因、运行记录和 `handoff_created` 快照。
3. `POST /api/v1/handoffs/{id}/items/{itemID}/confirm`：经理/管理员逐项确认；每次确认生成一条 `confirmed` 授权记录和 `item_confirmed` 快照。确认阶段授权不可用于召回。
4. `POST /api/v1/handoffs/{id}/activate`：所有必需项确认且对账通过后，签发目标代理任务租约，把对应授权改为 `active`，写入 `handoff_succeeded` 快照。
5. `POST /api/v1/recall`：召回时同时校验调用者与授权持有人、授权状态、租约有效期、记忆版本/保留期、交接状态、运行编号和快照哈希链。
6. `POST /api/v1/handoffs/{id}/fail` 或 `/complete`、`/revoke`：进入终态后撤销同任务授权并关闭/撤销租约，写入失败、完成或撤销快照与审计事件。
7. `GET /api/v1/reconcile`：核对运行编号连续性、引用完整性、快照哈希链、终态权限回收和到期租约。
8. `POST /api/v1/mock/scenario`：在独立临时 JSON 目录中运行完整 mock 剧本并返回逐条用例报告。

## JSON 持久化

`--data-dir` 下每个集合一个 JSON 文件，写入使用临时文件、`fsync` 和原子 `rename`；服务内用互斥锁串行化状态变更：

- `meta.json`：schema 版本、运行/快照/事件单调序列和种子标记。
- `agents.json`：旧代理、新代理、越权 mock、经理、审计、安全和管理员。
- `memories.json`：记忆内容、任务范围、分类、版本、保留期限和来源。
- `runs.json`：单调运行编号及关联交接单、源/目标代理和状态。
- `handoffs.json`：交接单、逐项清单、确认人、备注、授权 ID、排除项和终态原因。
- `authorizations.json`：授权记录，包含授权来源、记忆原始来源、持有人、范围、状态、租约、到期时间和撤销原因。
- `leases.json`：任务租约，包含来源、持有人、资源、范围、签发/到期/释放/撤销时间。
- `snapshots.json`：带前序哈希和 SHA-256 校验和的历史快照链。
- `audit-events.json`：确认、激活、召回允许/拒绝、到期、失败、完成和撤销事件。

## 角色与鉴权

请求 JSON 可携带 `actor: {"id":"...","role":"..."}`，也可使用 `X-Actor-ID` 与 `X-Actor-Role` 请求头。

- `coordinator` / `manager` / `admin`：创建交接单、逐项确认、激活、失败或完成。
- `security` / `admin`：紧急撤销交接。
- `auditor`：读取运行、快照、授权、租约、事件和对账结果。
- `agent`：只能使用属于自己的有效授权与租约调用召回；角色本身不授予记忆内容。

召回不依赖隐式所有权。即使是种子中的旧代理，也必须出示 `grantId`；交接失败或任务结束后其授权会被撤销，再次召回返回 `403` 或 `403` 风格的 `expired` 错误码。

## API 示例

```sh
BASE=http://127.0.0.1:8080
MANAGER='{"id":"manager-lin","role":"manager"}'

curl -sS -X POST "$BASE/api/v1/handoffs/preview" \
  -H 'Content-Type: application/json' \
  -d "{\"actor\":$MANAGER,\"taskId\":\"task-handoff-demo\",
       \"sourceAgentId\":\"agent-orion-old\",
       \"targetAgentId\":\"agent-nova-new\",\"leaseTtlSeconds\":1800}"

curl -sS -X POST "$BASE/api/v1/handoffs" \
  -H 'Content-Type: application/json' \
  -d "{\"actor\":$MANAGER,\"taskId\":\"task-handoff-demo\",
       \"sourceAgentId\":\"agent-orion-old\",
       \"targetAgentId\":\"agent-nova-new\",\"leaseTtlSeconds\":1800}"

# 从创建响应读取 handoff id 和 checklist[].id，然后逐项确认
curl -sS -X POST "$BASE/api/v1/handoffs/$HANDOFF_ID/items/$ITEM_ID/confirm" \
  -H 'Content-Type: application/json' \
  -d "{\"actor\":$MANAGER,\"note\":\"已核对来源与期限\"}"

curl -sS -X POST "$BASE/api/v1/handoffs/$HANDOFF_ID/activate" \
  -H 'Content-Type: application/json' -d "{\"actor\":$MANAGER}"

curl -sS -X POST "$BASE/api/v1/recall" \
  -H 'Content-Type: application/json' \
  -d '{"actor":{"id":"agent-nova-new","role":"agent"},
       "memoryId":"mem-brief","grantId":"grant-...","leaseId":"lease-...",
       "handoffId":"handoff-...","runNumber":3}'

curl -sS "$BASE/api/v1/reconcile"
curl -sS -X POST "$BASE/api/v1/mock/scenario" -H 'Content-Type: application/json' -d '{}'
```

常用读取接口：`GET /api/v1/handoffs`、`GET /api/v1/handoffs/{id}`、`GET /api/v1/authorizations?taskId=...`、`GET /api/v1/leases`、`GET /api/v1/runs`、`GET /api/v1/snapshots`、`GET /api/v1/events`、`GET /api/v1/memories`。

## 关键不变量

- 预览和创建只纳入同任务、状态有效、未过保留期且目标具备分类能力的记忆；其他任务、过期、撤回和受限记忆进入 `excluded` 并写明原因。
- 逐项确认只创建 `confirmed` 授权记录；只有全部必需项确认且激活成功后才出现 `active` 授权和有效租约。
- 交接失败不会激活任何新授权；失败分支中的确认授权和同任务旧代理授权都会撤销，快照记录 `authorization_expansion_blocked=true`。
- 任务完成或安全撤销会回收同任务授权与租约；旧代理使用种子 `grant-old-*` 或新代理使用交接授权再次召回均被拒绝。
- 租约或授权到期后，召回返回 `expired`，对账扫描把记录迁移为 `expired` 并追加快照。
- 每个快照包含序号、前序哈希和 SHA-256 校验和；`GET /api/v1/reconcile` 会检测断链、篡改、重复/缺失运行编号、悬空引用和终态未回收权限。
- mock 剧本使用可控时钟，不依赖 sleep 或网络；包含 13 个断言用例，覆盖正常召回、不存在授权、越权重放、清单外受限记忆、伪造运行编号、超期租约、任务结束旧代理、失败后新旧代理召回和最终对账。

## 代码结构

- `internal/domain/model.go`：领域实体、状态常量、角色、时钟和对账报告。
- `internal/store/store.go`：JSON 集合加载、互斥锁、原子写入。
- `internal/service/preview.go`：清单裁剪、期限排序和排除原因。
- `internal/service/create.go`、`checklist.go`：运行编号分配与逐项确认/拒绝。
- `internal/service/activate.go`、`terminate.go`：激活发租和失败/完成/撤销回收。
- `internal/service/recall.go`、`expiry.go`、`reconcile.go`：召回鉴权、到期扫描和快照/运行核对。
- `internal/mock/scenario.go`：确定性本地 mock 攻击与生命周期剧本。
- `internal/httpapi`：标准库 HTTP 路由、DTO 和错误映射。
- `cmd/demo/main.go`：命令行 mock 报告入口；根目录 `main.go` 是 HTTP 服务入口。

## 测试

- `internal/store/store_test.go`：JSON 集合持久化、重载和原子写。
- `internal/service/workflow_test.go`：裁剪顺序、完整确认激活召回、越权和伪造运行编号。
- `internal/service/invariants_test.go`：失败不扩权、旧代理回收、超期租约和快照篡改检测。
- `internal/mock/scenario_test.go`：完整 mock 剧本全部用例通过。
- `internal/httpapi/server_test.go`：HTTP 全链路、请求头 actor、404/403 映射和 mock 端点。
