# flaky-evidence

`flaky-evidence` 是一个只依赖 Go 1.24 标准库的本地服务，用于在多轮运行中比较测试的
**随机输入**、**时钟/时序** 与 **共享资源锁**，并留下可校验的运行证据。它不会把偶发失败
自动升级为通过，也不会让代码变化后的旧结论继续生效。

## 快速开始

```bash
go test ./...
go run ./cmd/flaky-evidence demo
```

`demo` 会运行三个场景并把证据写入 `artifacts/`：

| 场景 | 预期结论 | 含义 |
| --- | --- | --- |
| `flaky-three-axes` | `flaky` | 通过/失败混合，随机、时序、锁竞争三轴均有波动证据 |
| `stable-pass` | `stable_pass` | 全部通过，仅对本次代码指纹有效 |
| `stable-random-fail` | `stable_fail` | 全部失败，确定性失败而非偶发 |

输出示例：

```text
demo flaky-three-axes: id=cmp-... verdict=flaky passed=6 failed=6 fingerprint=69da2b249e8b
DEMO_OK archive=.../artifacts/evidence reports=.../artifacts campaigns=3 attempts=24 verification=ok
```

## 证据文件

每次运行写入 `artifacts/evidence/<campaign-id>/`：

- `campaign.json`：调用方、目标、Profile、代码版本、所有 attempt、跨运行统计与信号。
- `attempts/attempt-NNN.json`：单次输入的种子、mock 样本、时钟证据、锁证据、失败最小复现。
- `receipt.json`：campaign 与所有 attempt JSON 的 SHA-256 与字节数。
- `dispositions.json`：人工处置记录，不影响已封存的 receipt。
- `../index.json`：追加式历史快照目录，重复运行不会覆盖旧 campaign。

`demo` 还会在 `artifacts/` 写入：

- `attempt-records.json`：全部 attempt 记录与绑定的代码版本。
- `minimal-reproduction.json`：最值得复现的失败样本（多轴优先）。
- `verification-receipt.json`：回执校验结果与各 campaign 的处理状态。
- `demo-run.log`：本次演示的控制台证据。

## 核心命令

```bash
# 运行一次自定义 campaign
go run ./cmd/flaky-evidence run \
  --runs 12 --seed 20261207 --rate 0.25 \
  --delay-min 1 --delay-max 11 --deadline 8 \
  --lock-hold-min 0 --lock-hold-max 10 --lock-budget 10

# 从归档种子重放某个失败 attempt；--strict 在过期/不一致时退出非零
go run ./cmd/flaky-evidence replay \
  --archive artifacts/evidence --campaign <id> --attempt 4 --strict

# 重算所有 receipt 哈希
go run ./cmd/flaky-evidence verify --archive artifacts/evidence

# 查看历史快照或单个 campaign（含 freshness/minimal repro）
go run ./cmd/flaky-evidence list
go run ./cmd/flaky-evidence show --campaign <id>

# 记录人工处置；过期结论会被拒绝
go run ./cmd/flaky-evidence disposition \
  --campaign <id> --decision confirmed_flaky --actor reviewer --reason "mixed axes"

# HTTP 服务
go run ./cmd/flaky-evidence serve --addr 127.0.0.1:8080 --demo
```

## HTTP 接口

`serve` 默认监听 `127.0.0.1:8080`，响应带缩进 JSON：

- `GET /healthz`
- `GET /api/campaigns`：历史快照，含 `stale`、`effective_status`、波动信号。
- `GET /api/campaigns/{id}`：完整 campaign、attempt、`fluctuation.signals`、最小复现与 freshness。
- `GET /api/campaigns/{id}/attempts/{n}`：单次运行证据。
- `GET /api/campaigns/{id}/fluctuation`：输入/时钟/锁三轴统计。
- `GET /api/campaigns/{id}/repro`：失败最小复现。
- `GET/POST /api/campaigns/{id}/dispositions`：读取或记录人工处置。
- `POST /api/campaigns`：按 JSON `CampaignRequest` 现场运行并归档。
- `GET /api/verify`：回执校验。

## 保证

- **不自动通过偶发失败**：`0 < passed < runs` 判为 `flaky`，`auto_pass=false`，
  `requires_manual_review=true`；人工处置也不能写成 `auto_pass`。
- **结论绑定代码版本**：campaign 创建时一次性捕获 `sha256-tree-v1` 指纹与 git 状态，
  所有 attempt 复用同一份版本；指纹变化后读取侧返回 `stale=true`、`effective_status=expired`，
  且拒绝继续记录处置。
- **重复运行保留历史**：新运行生成新 campaign 目录并追加到 `index.json`；相同指纹表示同一
  代码版本，不同指纹表示新快照，旧快照不被覆盖。
- **确定性随机轴**：attempt 种子由 campaign seed 与 attempt 推导，本地 mock 以固定顺序
  生成 random value、delay、lock hold；重放要求随机轴逐字段一致，时序/锁数值允许调度差异。
- **可校验回执**：`verify` 重算 campaign 与每个 attempt 的 SHA-256，篡改或缺失 attempt
  都会使校验失败。

## 测试

```bash
go test ./...
go test -race ./...
```

测试覆盖代码指纹变化、锁预算与竞争、mock 回归样本、三类 verdict、处置规则、
回执篡改检测以及 HTTP 波动证据响应。
