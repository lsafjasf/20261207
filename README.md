# reviewdedupe — 多轮代码评审去重与锚点快照服务

纯 Go 1.24 标准库实现的代码评审服务，不依赖第三方模块或外部服务。它把同一评审意见在多轮提交中的重复出现合并为一条 canonical comment，并把版本化执行结果、对话链、解决/重开/责任人动作、行号迁移历史和资源租约写入同一个 JSON 快照。

## 核心语义

- **三元组去重**：去重键由 `repository + 规范化文件路径 + 代码行 + 问题类型 + 建议版本` 计算 SHA-256 摘要；路径会转成 slash 形式并清理 `./`，类型和版本会 trim、折叠空白并小写化。
- **多轮合并**：相同去重键的后续提交只增加 `occurrences`、来源和对话，不创建新评论；后续提交只更新本次携带的受影响评论，其他评论的 `updated_at` 和锚点不变。
- **版本化对话链**：每次提交生成一个 `ExecutionResult`，包含执行结果版本、分析器版本、修订/SHA、状态、证据和有序 `Turn`；评论线程按 turn ID 去重保留对话链。
- **状态动作去重**：`resolve`、`reopen`、`assign` 可来自评论内嵌动作或独立 API；稳定动作 ID 重放只幂等应用状态，不重复追加动作记录。
- **JSON 快照**：服务每次变更后原子写临时文件、`fsync` 并 rename；状态文件默认权限 `0600`。快照包含 canonical comments、executions、revisions、leases、stale references 和统计。
- **旧行号失效**：提交可带当前文件上下文；行越界或上下文与修订文件不一致时标记 `line-out-of-range` / `context-mismatch`，不更新活动锚点，只把旧引用和失效证据追加到 `anchor_history`。
- **重命名/变基/强推**：本地 Mock 修订提供显式 `AnchorMapping`。重命名、作者改线、rebase 会把旧锚点归档并把当前锚点移动到新坐标；force-push 后旧 SHA/旧行只进入历史，当前评论只引用新历史中的坐标。
- **历史留存**：每条 `AnchorHistory` 都保存旧路径/行、修订 ID、commit SHA、迁移原因、映射置信度、来源提交、归档时处理状态以及当时的资源租约引用（ID、owner、fence、到期时间）。
- **资源租约**：支持按 `repo:<repository>` 资源获取、续期、释放和 fence；提交携带 `lease_id` 时会校验租约仍有效且资源匹配，锚点历史会固化租约快照。
- **原生控制台**：`internal/review/web/index.html` 以 `go:embed` 打包，使用原生 HTML/CSS/JavaScript，可查看统计、评论、对话链、锚点历史、动作、执行结果、修订映射和租约，并可直接调用状态动作与 Mock 场景。

## 目录

```text
cmd/reviewd/main.go              # serve / demo / mock 三个子命令
cmd/mockdemo/main.go             # 兼容入口：运行 11 幕本地 Mock
internal/review/types.go         # JSON 领域契约
internal/review/fingerprint.go   # 去重键与确定性 ID
internal/review/anchor.go        # 重命名/变基/强推映射与旧行校验
internal/review/service.go       # 锁、快照克隆、统计和查找
internal/review/ingest.go        # 提交编排、合并、锚点迁移
internal/review/actions.go       # 解决/重开/指派与幂等
internal/review/leases.go        # 资源租约
internal/review/http.go          # net/http API 与内嵌控制台
internal/mock/scenario.go        # embedded Mock 加载/执行/校验
internal/mock/testdata/scenario.json
internal/demo/demo.go            # 生成状态与快照证据
scripts/demo.sh                  # 测试、演示、HTTP 冒烟
```

## 快速运行

```bash
# Go 1.24 工具链（本机也可用默认 Go 1.27，go.mod 声明 go 1.24）
/home/hj/go124/go/bin/go test -count=1 ./...

# 运行确定性 11 幕 Mock，并生成 JSON 快照与报告
go run ./cmd/reviewd demo \
  -state data/reviewdedupe.json \
  -snapshot artifacts/review-snapshot.json \
  -report artifacts/mock-demo-report.json

# 启动 HTTP 服务并在启动时灌入 Mock 场景
go run ./cmd/reviewd serve -addr 127.0.0.1:18048 \
  -data data/reviewdedupe.json -seed-mock

# 仅启动本地 Mock 样本 HTTP 源
go run ./cmd/reviewd mock -addr 127.0.0.1:18098

# 一键验证脚本
bash scripts/demo.sh
```

控制台地址：<http://127.0.0.1:18048/>。

## HTTP API

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/healthz` | 健康检查与 schema 版本 |
| GET | `/` | 原生 HTML/JavaScript 控制台 |
| POST | `/api/submissions` | 提交一轮评审、评论、对话和内嵌动作 |
| GET | `/api/snapshot` | 完整 JSON 快照 |
| GET | `/api/comments?repo=&status=&issue_type=&assignee=&stale=` | 查询 canonical 评论 |
| GET | `/api/comments/{id}` | 评论详情、对话链和锚点历史 |
| POST | `/api/comments/{id}/actions` | 执行 `resolve` / `reopen` / `assign` / `note` |
| GET | `/api/executions` | 版本化执行结果 |
| GET | `/api/revisions` | 修订、重命名和行映射样本 |
| GET | `/api/leases` | 租约列表 |
| POST | `/api/leases` | 获取租约 `{resource,owner,ttl_seconds,id?}` |
| POST | `/api/leases/{id}/renew` | 续期租约 |
| POST | `/api/leases/{id}/release` | 释放租约 |
| POST | `/api/demo/run` | 在已配置演示运行器时重放本地 Mock |

## 本地 Mock 样本

`internal/mock/testdata/scenario.json` 是可复现的 11 幕样本，`internal/mock/scenario_test.go` 会自动执行并校验：

| 幕 | 场景 | 预期结果 |
| --- | --- | --- |
| 1 | 初始两条评论 | 创建 C1 `engine.go:17 bug v1`、C2 `policy.go:33 style v1` |
| 2 | 不同外部 ID 重复提交同一三元组 | 2 条合并，不新建评论 |
| 3 | 解决 C1、指派 C2 | 动作写入 canonical 评论 |
| 4 | 重开 C1 | 状态变为 `reopened` |
| 5 | 重放相同动作 ID | 2 个动作幂等去重 |
| 6 | 作者修改并插入两行 | C1 映射 `engine.go:17 → engine.go:19`，历史归档旧行 |
| 7 | 旧上下文/旧行号再次提交 | `context-mismatch`，只追加失效历史 |
| 8 | 文件重命名 | `engine.go:19 → processor.go:21`（`file-rename`） |
| 9 | rebase 位移 | `processor.go:21 → processor.go:24`（`rebase`） |
| 10 | force-push 重写 SHA | `processor.go:24@dddd… → processor.go:22@eeee…`，旧坐标仅留历史 |
| 11 | 强推后重复提交 C1/C2 | 全部合并；C2 未受影响保持原锚点 |

一次完整演示的不变量为：2 条 canonical comments、11 个 executions、4 次锚点迁移、5 条 `anchor_history` 记录、1 条 stale reference、2 个重复动作；每条历史都带 `source`、`processing_status` 和 `lease`。

请求示例：

```bash
curl -s http://127.0.0.1:18048/api/snapshot | jq '.comments[] | {id,status,assignee,path,line,dedupe_key}'

curl -s -X POST http://127.0.0.1:18048/api/comments/c_xxx/actions \
  -H 'Content-Type: application/json' \
  -d '{"id":"act-manual-1","type":"resolve","actor":"you"}'
```

## JSON 快照契约

顶层快照字段：

```json
{
  "schema_version": "reviewdedupe/v1",
  "generated_at": "2026-12-07T01:40:00Z",
  "fence_counter": 1,
  "comments": [],
  "executions": [],
  "revisions": [],
  "leases": [],
  "submission_ids": [],
  "stale_references": [],
  "stats": {}
}
```

`Comment` 中同时保留：

- 当前有效锚点 `anchor`：`path`、`line`、`revision_id`、`commit_sha`、`valid`、上下文；
- 去重身份 `dedupe_key` 与首次键 `original_dedupe_key`；
- 多轮来源 `sources` 和版本化 `conversation`；
- 去重后的动作 `actions`；
- 不可变行号历史 `anchor_history`，其中包含来源、处理状态、租约和映射；
- 当前资源租约引用 `lease`。

演示命令会把同一份服务状态导出到 `artifacts/review-snapshot.json`，并把每幕报告写入 `artifacts/mock-demo-report.json`。运行时状态默认写入 `data/reviewdedupe.json`；`scripts/demo.sh` 会使用临时/默认路径重新生成证据。

## 测试与验证

```bash
/home/hj/go124/go/bin/gofmt -w cmd internal
/home/hj/go124/go/bin/go vet ./...
/home/hj/go124/go/bin/go test -count=1 ./...
/home/hj/go124/go/bin/go test -race -count=1 ./...
bash scripts/demo.sh
```

测试覆盖：去重键规范化与区分度、重复提交幂等、来源累计、动作 ID 去重、状态流转、租约资源校验/释放、原子 JSON 持久化与 `0600` 权限、锚点链映射、旧上下文失效、HTTP 端到端路由和内嵌控制台、11 幕 Mock 不变量及重放幂等。

## 实现边界

- 仅使用 Go 标准库：`net/http`、`encoding/json`、`crypto/sha256`、`embed`、`sync`、`os`、`path/filepath` 等。
- Mock 数据为仓库内确定性 JSON，不访问 GitHub、网络或外部模型。
- 不把旧行号当作当前代码引用；真实 Git 工作树解析可在后续接入 `git diff`/blame，但当前契约已用本地 Mock 的重命名与变基样本完整验证迁移规则。
