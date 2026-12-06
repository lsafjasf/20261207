# DeckFlow：可溯源演示稿服务

基于研究材料生成演示稿的后端服务。仅使用 **Go 1.24 标准库**（无第三方依赖），
把“页面主张必须能回到原文”落地为完整的数据链路与业务规则。

## 需求到实现的映射

| 需求 | 实现 |
| --- | --- |
| 主张能回到原文 | `claim → evidence → document_version → paragraph` 链路，`GET /api/slides/{id}/trace` 返回段落原文 |
| 绑定幻灯片、段落、证据版本 | 证据绑定版本+段落；主张记录 `bound_version`；幻灯片记录 `bound_version` 与 `content_version` |
| 按步骤开放的操作服务 | 工作流五阶段 `ingest → evidence → draft → review → publish`，每阶段返回 `available_actions` |
| 逐页调整内容 | 幻灯片 `draft/reopened` 可编辑、`confirmed` 锁定；支持逐页 `reopen` 与 `confirm` |
| 引用关系/人工改写/发布快照投递为 JSON | `deliveries/citations`、`deliveries/rewrites`、`deliveries/snapshot` 按角色写文件 |
| 资料更新只重开相关页面 | 新版本按段落 `stable_key` 比对，仅把命中变化段落的已确认页面置为 `reopened` |
| 删除证据不能让主张继续有效 | 证据软删除后，引用它的主张级联为 `unsupported`，并阻断确认与发布快照 |
| 本地 mock 标题/讲稿候选 | 纯本地生成器，候选保留 `source`、`status`、`caller`，采纳时写入人工改写 |

## 架构

```
cmd/deckflow            程序入口：标准库 http.Server、日志中间件、优雅关闭
internal/domain         领域模型与状态结构（文档/版本/段落/证据/主张/页面/候选…）
internal/service        业务规则：门禁、级联、溯源、mock、JSON 投递、原子持久化
internal/httpapi        net/http + ServeMux 路由（Go 1.22+ 方法与 {id} 模式）
data/state.json         全量状态（临时文件 + rename 原子写）
data/deliveries/*.json  三类投递产物
```

调用方身份通过请求头传递：`X-Caller`（名称）与 `X-Role`（`viewer|editor|reviewer|admin`）。
所有写操作记录审计日志，`GET /api/audit` 仅 admin 可读。

## 运行

```bash
go run ./cmd/deckflow
# 可选环境变量
# DECKFLOW_ADDR=:8080  DECKFLOW_DATA=./data
```

测试：

```bash
go test ./...
go test -race ./...
```

## 权限与阶段

- 角色级别：`viewer(1) < editor(2) < reviewer(3) < admin(4)`。
- 投递权限：引用关系/人工改写需 `reviewer`，发布快照需 `admin`。
- 阶段门禁：操作在“达到最低阶段”后开放；材料更新、证据删除、主张重绑、页面重开等
  修复操作在后续阶段保持可用，因此发布前删除证据仍会让主张失效并阻断快照。
- 阶段推进（admin）带门禁：无材料不能进 evidence、无证据不能进 draft、
  页面无主张不能进 review、有页面未确认或有失效主张不能进 publish。

## API 概览

| 方法与路径 | 最低角色 | 最低阶段 | 说明 |
| --- | --- | --- | --- |
| `POST /api/documents` | editor | ingest | 接入材料，生成版本与段落 |
| `POST /api/documents/{id}/versions` | editor | ingest | 更新材料，返回重开页面影响面 |
| `GET /api/versions/{id}` | viewer | - | 查看版本与段落原文 |
| `POST /api/evidence` | editor | evidence | 绑定版本+段落创建证据 |
| `DELETE /api/evidence/{id}` | editor | evidence | 软删除并级联失效主张 |
| `POST /api/slides` | editor | draft | 新增页面 |
| `PATCH /api/slides/{id}` | editor | draft | 逐页改写，自动留 Rewrite |
| `POST /api/slides/{id}/confirm` | reviewer | review | 逐页确认（校验失效主张） |
| `POST /api/slides/{id}/reopen` | editor | review | 手动重开页面 |
| `GET /api/slides/{id}/trace` | viewer | - | 主张一路追溯到原文 |
| `POST /api/slides/{id}/candidates` | editor | draft | 本地 mock 生成标题/讲稿候选 |
| `POST /api/candidates/{id}/handle` | editor | draft | 采纳/拒绝候选并留痕 |
| `POST /api/claims` | editor | draft | 创建主张并绑定证据版本 |
| `POST /api/claims/{id}/rebind` | editor | draft | 重绑有效证据修复失效主张 |
| `POST /api/deliveries/citations` | reviewer | review | 投递引用关系 JSON |
| `POST /api/deliveries/rewrites` | reviewer | review | 投递人工改写 JSON |
| `POST /api/deliveries/snapshot` | admin | publish | 投递发布快照 JSON |
| `GET /api/workflow` | viewer | - | 当前阶段、开放操作、阻断项 |
| `POST /api/workflow/advance` | admin | - | 推进到下一阶段 |
| `GET /api/deliveries` | reviewer | - | 投递历史 |
| `GET /api/audit` | admin | - | 审计日志 |

## 端到端示例

```bash
# 1) 接入材料
curl -s -X POST localhost:8080/api/documents \
  -H 'X-Caller: ed1' -H 'X-Role: editor' -H 'Content-Type: application/json' \
  -d '{"title":"研究材料","paragraphs":[{"stable_key":"p1","text":"版本绑定可追溯。"}]}'

# 2) admin 推进阶段，editor 建证据 / 页面 / 主张（见 API 表顺序）
# 3) reviewer 确认页面并投递引用关系
curl -s -X POST localhost:8080/api/deliveries/citations \
  -H 'X-Caller: rv1' -H 'X-Role: reviewer'

# 4) 溯源：主张回到段落原文
curl -s localhost:8080/api/slides/$SLIDE_ID/trace \
  -H 'X-Caller: v1' -H 'X-Role: viewer'

# 5) admin 在 publish 阶段投递快照
curl -s -X POST localhost:8080/api/deliveries/snapshot \
  -H 'X-Caller: admin1' -H 'X-Role: admin'
```

投递文件为统一信封：`kind / generated_at / caller / role / count / payload`，
确保来源、处理状态与调用方随 JSON 一并落盘。
