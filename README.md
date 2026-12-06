# commitd — 提交说明管理服务

仅使用 Go 1.24 标准库实现的提交说明（commit message）管理 HTTP 服务。改动摘要来自
本地 mock，无任何第三方依赖；状态以 JSON 文件原子写入本地数据目录，服务重启后自动加载。

## 需求映射

- **提交说明反映真实改动、不夸大范围**：说明只能由观察到的 `ChangeUnit` 生成，每个候选
  记录来源 `source` 与 `changeUnitIds`，不含未观察到的内容。
- **差异、测试和关联任务生成候选**：候选生成的输入是文件差异（`path/changeType`）、
  测试证据（`testName/testStatus`）与关联任务（`tasks`），见 `POST /candidates`。
- **可分批确认、逐段编辑的管理接口**：提案由多个独立 `segment` 组成，
  `PUT /proposals/{id}/segments/{seg}` 只修改指定段，其它段保持不变。
- **人工版本与审阅记录保留旧值**：每次人工编辑追加不可变 `SegmentVersion`；每次审阅
  追加 `ReviewRecord`，旧状态保存在 `from` 字段，历史只增不删。
- **归档到 JSON 文件**：`POST /proposals/{id}/archive` 把人工版本与审阅记录原样写入
  `archive.json`，并可通过 `GET /archive` 读取。
- **多提交合并保留来源**：`POST /merges` 在 `sources` 中保留每个来源提案、候选、
  改动单元 ID 及提案版本号。
- **生成内容不把未执行测试写成通过**：`TestStatus` 区分 `unknown/passed/failed/skipped`；
  `ValidateCandidate` 拒绝把无执行证据的测试标为 `passed`，mock 与合并都不会提升状态。
- **从本地 mock 取得改动摘要**：`internal/mocksummary` 纯本地、确定性产出，无外部调用。
- **合并后来源与人工编辑可追溯、可核对当前状态**：`GET /merges/{id}/verify` 依据当前
  改动单元证据与提案状态重算并报告漂移（`inSync/problems`）。

## 运行

```bash
go run ./cmd/commitd -addr :8080 -data ./data
```

数据目录下的 JSON 文件：

- `state.json`：改动单元、候选、提案、合并提交（临时文件 + rename 原子写，权限 0600）。
- `archive.json`：归档的人工分段版本与审阅记录。

## 测试

```bash
go test ./...
go test -race ./...
```

一条可直接运行的端到端示例脚本：`scripts/demo.sh`。

## HTTP 接口

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/healthz` | 健康检查 |
| POST | `/changes/refresh` | 从本地 mock 拉取改动单元（差异/测试/任务） |
| GET | `/changes` | 列出已观察的改动单元 |
| POST | `/candidates` | 按改动单元集合生成提交说明候选 |
| GET | `/candidates` | 列出候选 |
| POST | `/proposals` | 从候选创建分段提案（草稿） |
| GET | `/proposals`、`/proposals/{id}` | 列出/获取提案 |
| PUT | `/proposals/{id}/segments/{seg}` | 逐段人工编辑，保留旧版本 |
| GET | `/proposals/{id}/segments/{seg}/history` | 读取某段全部版本 |
| POST | `/proposals/{id}/reviews` | 提交审阅（approved/rejected），追加留痕 |
| GET | `/proposals/{id}/reviews` | 读取审阅留痕 |
| POST | `/proposals/{id}/archive` | 归档人工版本与审阅记录到 JSON |
| POST | `/merges` | 合并多个已批准提案，保留来源 |
| GET | `/merges/{id}` | 读取合并提交 |
| GET | `/merges/{id}/verify` | 对照当前状态核对来源与测试证据 |
| GET | `/archive` | 读取归档文件 |

## 目录结构

```
cmd/commitd/            服务入口
internal/commit/        领域模型、候选、分段提案、审阅、归档、合并与核对
internal/httpapi/       Go 1.24 ServeMux 方法路由与 JSON handler
internal/mocksummary/   本地确定性改动摘要与候选生成器
internal/store/         JSON 文件原子读写
scripts/demo.sh         端到端演示
```

## 诚实性保证

- 测试状态只有四种且互不混用：未执行的测试始终是 `unknown`，文案明确写 “not executed”。
- 候选在持久化前经过 `ValidateCandidate`：任何把未执行测试标成 `passed` 的候选都会被拒绝。
- 合并时若同一测试出现多条证据，按 `failed > unknown > skipped > passed` 取最保守状态，
  避免把不确定结果升级成通过。
- `verify` 用当前证据重算测试声明：证据变化（例如重跑后由 passed 变 failed）会在
  `problems` 中报告漂移，而不是静默改写历史提交说明。
