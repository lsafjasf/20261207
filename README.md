# 20261207

## Go 1.24 标准库 SDK 废弃分批通知系统

本模块实现一条完整的 SDK 废弃治理流水线，所有输入来自本地 mock，无外部依赖：

1. **多版本调用样本**：`testdata/mock/call_samples.json` 提供不同 SDK/Go 版本与调用量样本。
2. **使用点扫描**：`internal/scanner` 用 `go/ast` 扫描服务源码，命中 `testdata/catalog/deprecated.json`
   中登记的 Go 1.24 标准库废弃符号（选择器与整包级规则均支持）。
3. **升级风险**：`internal/risk` 综合严重度、去重符号数、调用量、当前 Go 版本与替换 API 的最低
   版本要求打分，输出 critical/high/medium/low，并标记升级阻断原因。
4. **分批通知**：`internal/batch` 按调用量分层（百万级/二十万级/常规）、SDK 版本、负责人分组，
   高风险高调用量优先；`batch_query.json` 是按批次返回的查询输出，内含受影响项目明细。
5. **通知回执**：`internal/notify` 生成回执并做内容寻址 JSON 快照。调用方升级后（扫描无废弃使用点，
   或回执被标记 `upgraded`）自动停止重复提醒。
6. **例外审批**：`internal/approval` 每次修订都把旧的 reason/status/expiresAt 追加进 `history`，
   旧值不覆盖、不丢失，并单独生成审批快照；过期例外自动失效。
7. **下线门禁**：`internal/gate` 汇总迁移结果，未迁移项目阻断最终下线；有效例外单列且同样阻断。
8. **未知字段**：`internal/unknown` 反射对照结构体标签递归收集未声明字段，连同完整原始记录写入
   `runtime/state/pending_fields.json`，状态为 `pending_confirmation`，只进待确认、绝不丢弃。

## 目录

```
cmd 入口:            main.go
流水线装配:          internal/app
AST 扫描:            internal/scanner
风险评估:            internal/risk
分批与批次查询:      internal/batch
通知回执与抑制:      internal/notify
例外审批与旧值:      internal/approval
下线门禁:            internal/gate
本地 mock 与状态:    internal/store
未知字段捕获:        internal/unknown
数据与样例服务:      testdata/
运行产物:            artifacts/      (报告)
                     runtime/state/  (回执/审批/待确认状态)
                     runtime/snapshots/ (不可变 JSON 快照)
```

## 命令

```bash
go run . scan              # 扫描并产出 artifacts/impact_report.json
go run . batches           # 按批次返回受影响项目查询输出
go run . notify            # 发送一轮通知并快照回执
go run . pending           # 查看待确认未知字段（保留原始记录）
go run . request-exception -project <id> -symbol <symbol> -reason <text>
go run . approve           # 批准例外，旧值进入 history 并快照
go run . revoke            # 撤销例外，旧值同样保留
go run . mark-upgraded <id>  # 标记调用方已升级，停止重复提醒
go run . gate              # 评估最终下线门禁
go run . run-all           # 一次执行 scan -> batches -> notify -> gate
./scripts/demo.sh          # 干净环境端到端演示
```

## 测试

```bash
go vet ./...
go test ./...
```

测试覆盖未知字段捕获、AST 选择器/整包命中、风险分级与升级阻断、分批键、提醒抑制、
审批历史保留、过期处理与下线门禁。
