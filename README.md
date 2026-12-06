# prefgate — 项目隔离的偏好记忆服务

仅使用 Go 1.24 标准库实现的 JSON 文件持久化 HTTP 服务。它把同一用户在不同项目、
不同用途和不同有效期内的偏好候选严格隔离；展示跨项目冲突来源时只做并列看板，
不会把旧项目结论自动带入新会话。跨项目借用必须有单独的明确授权；项目删除后，
关联候选、记忆、授权和会话同步失效，并为每个失效资源记录失败原因。

## 需求映射

| 需求 | 实现 |
| --- | --- |
| 按项目、用途、有效期隔离记忆候选 | 所有候选/记忆使用 `userId + projectId + purpose` 作为隔离边界；`validFrom/validUntil` 由 `TimeRange.ActiveAt` 过滤，过期和未来候选不会进入当前会话。 |
| 按版本的服务接口并列展示来源 | 同时提供 `/api/v1` 与 `/api/v2`；`GET /api/versions` 列出接口版本，`GET /api/source-board` 按 `key` 聚合来源，`GET /api/source-board/by-interface` 并列返回 v1/v2 视图。v2 使用 `side-by-side-sources` 展示。 |
| 合并、拒绝、引用快照按当前权限形成 JSON 文件 | 合并、拒绝、引用、授权和借用动作都写 `data/snapshots/*.json`；快照内保存当时 principal、权限列表和脱敏后的 items。 |
| 跨项目借用必须单独授权 | `POST /api/v2/cross-project-authorizations` 必须显式 `confirmed=true` 和 consent 文本，且需要 `cross-project:grant`；随后 `POST /api/v2/borrows` 必须携带有效 `authorizationId`。 |
| 旧项目结论不能渗入新会话 | `POST /api/v2/sessions` 绑定精确项目和用途；`GET /api/v2/sessions/{id}/preferences` 只返回同用户、同项目、同用途且当前有效的记忆。种子中的 `proj-gamma` 初始没有任何偏好。 |
| 本地 mock 产出相反偏好 | 内置确定性 mock：`proj-alpha/editor_style/indent_style=2-spaces`，`proj-beta/...=tabs`；另有过期行宽规则、Beta 被拒绝引号候选和 Gamma 未来候选。 |
| 项目删除后偏好同步失效并记录失败原因 | `DELETE /api/v2/projects/{id}` 或 `POST .../delete` 将项目置为 `deleted`，级联失效候选/记忆、撤销授权、关闭会话，并向 `data/failures.json` 写入 `project_deleted` / `origin_project_deleted` 记录。 |

## 权限模型

请求身份通过 `X-User-Id` 与 `X-Role` 传递；也支持 `Authorization: Bearer token-viewer|token-editor|token-reviewer|token-admin`。

| 角色 | 关键权限 |
| --- | --- |
| `viewer` | 读取项目/候选/记忆/会话/快照，创建引用快照；来源详情字段脱敏 |
| `editor` | viewer 全部权限，创建候选、合并、拒绝、播种 mock、发起已授权借用，可见来源详情 |
| `reviewer` | editor 全部权限，并可读取失败记录 |
| `admin` | 全部权限，包括创建/撤销跨项目授权、删除项目、读取审计 |

快照文件按动作发生时的角色生成：viewer 快照只保留来源 `kind/label`，不包含
`reference/excerpt/confidence` 等详情；editor/admin 快照保留完整来源证据。

## 运行与测试

```sh
go test ./...
go test -race ./...
go vet ./...

go run . -addr 127.0.0.1:8080 -data data
# 或
go build -o bin/prefgate .
./bin/prefgate -addr 127.0.0.1:8080 -data data
```

服务首次启动且数据目录为空时会自动播种本地 mock（11 条项目/候选/记忆记录）。
所有状态通过临时文件 + `rename` 原子写入；`data/` 已加入 `.gitignore`。

## HTTP API

所有业务接口同时挂载在 `/api/v1` 与 `/api/v2`，路径和请求体一致；v2 看板和
响应元数据强调并列来源。`GET /healthz` 与 `GET /api/versions` 不需要业务角色。

| 方法 | 路径 | 权限 | 说明 |
| --- | --- | --- | --- |
| `GET` | `/healthz` | 公开 | 健康检查 |
| `GET` | `/api/versions` | 公开 | 列出 v1/v2 服务接口版本 |
| `GET` | `/api/source-board/by-interface` | 读权限 | 并列返回 v1/v2 来源看板 |
| `POST` | `/api/{v}/projects` | `project:create` | 创建项目 |
| `GET` | `/api/{v}/projects` | `project:read` | 项目列表 |
| `GET` | `/api/{v}/projects/{id}` | `project:read` | 项目详情 |
| `DELETE` / `POST` | `/api/{v}/projects/{id}`、`/api/{v}/projects/{id}/delete` | `project:delete` | 删除项目并级联失效 |
| `POST` | `/api/{v}/mock/seed` | `mock:seed` | 幂等播种相反偏好 mock |
| `GET` | `/api/{v}/mock/scenarios` | 读权限 | 列出本地 mock 场景 |
| `POST` | `/api/{v}/candidates` | `candidate:write` | 创建隔离候选 |
| `GET` | `/api/{v}/candidates` | `candidate:read` | 按 `userId/projectId/purpose/status` 查询，默认过滤失效窗口外候选 |
| `GET` | `/api/{v}/candidates/{id}` | `candidate:read` | 候选详情 |
| `POST` | `/api/{v}/candidates/{id}/merge` | `candidate:merge` | 合并为记忆，同键旧活跃记忆被取代并写快照 |
| `POST` | `/api/{v}/candidates/{id}/reject` | `candidate:reject` | 拒绝候选并写快照 |
| `GET` | `/api/{v}/memories` | `memory:read` | 查询已合并记忆 |
| `GET` | `/api/{v}/memories/{id}` | `memory:read` | 记忆详情 |
| `POST` | `/api/{v}/sessions` | `session:create` | 创建项目/用途隔离会话 |
| `GET` | `/api/{v}/sessions/{id}` | `session:read` | 会话详情 |
| `GET` | `/api/{v}/sessions/{id}/preferences` | `session:read` | 返回该会话当前有效偏好 |
| `POST` | `/api/{v}/cross-project-authorizations` | `cross-project:grant` | 创建跨项目借用单独授权 |
| `GET` | `/api/{v}/cross-project-authorizations` | 读权限 | 授权列表 |
| `POST` | `/api/{v}/cross-project-authorizations/{id}/revoke` | `cross-project:grant` | 撤销授权并失效已借用记忆 |
| `POST` | `/api/{v}/borrows` | `borrow:create` | 凭有效授权复制来源偏好到目标项目 |
| `GET` | `/api/{v}/borrows` | `memory:read` | 列出带授权来源的借用记忆 |
| `POST` | `/api/{v}/snapshots/reference` | `snapshot:reference` | 按当前权限生成引用 JSON 快照 |
| `GET` | `/api/{v}/snapshots` | `snapshot:read` | 快照元数据列表 |
| `GET` | `/api/{v}/snapshots/{id}` | `snapshot:read` | 读取快照记录和权限裁剪后的内容 |
| `GET` | `/api/{v}/source-board` | 读权限 | 按 key 聚合候选/记忆与来源，标出冲突值 |
| `GET` | `/api/{v}/failures` | `failure:read` | 查询失败原因，可按 `projectId/reason` 过滤 |
| `GET` | `/api/{v}/audit` | `audit:read` | 管理审计事件 |

## 端到端示例

```sh
BASE=http://127.0.0.1:8080
ADMIN='-H X-User-Id:u-1001 -H X-Role:admin'
EDITOR='-H X-User-Id:u-1001 -H X-Role:editor'
VIEWER='-H X-User-Id:u-1001 -H X-Role:viewer'

# 1. 查看跨项目相反偏好与冲突来源
curl -s $VIEWER "$BASE/api/v2/source-board?purpose=editor_style" | jq '.board.groups[] | select(.key=="indent_style")'

# 2. 为新项目创建会话；Gamma 默认没有继承 Alpha/Beta
SID=$(curl -s $EDITOR -H 'Content-Type: application/json' \
  -d '{"projectId":"proj-gamma","purpose":"editor_style"}' \
  "$BASE/api/v2/sessions" | jq -r '.session.id')
curl -s $VIEWER "$BASE/api/v2/sessions/$SID/preferences" | jq '.count'

# 3. 未授权借用被拒绝，并记录 failure reason
curl -i -s $EDITOR -H 'Content-Type: application/json' \
  -d '{"authorizationId":"auth-missing"}' "$BASE/api/v2/borrows"

# 4. admin 单独授权 Alpha -> Gamma，editor 再执行借用
AUTH=$(curl -s $ADMIN -H 'Content-Type: application/json' \
  -d '{"sourceProjectId":"proj-alpha","targetProjectId":"proj-gamma","purpose":"editor_style",
       "memoryId":"mem-alpha-indent","confirmed":true,"ttlHours":24,
       "consentText":"I explicitly authorize borrowing Alpha indentation into Gamma."}' \
  "$BASE/api/v2/cross-project-authorizations" | jq -r '.authorization.id')
curl -s $EDITOR -H 'Content-Type: application/json' \
  -d "{\"authorizationId\":\"$AUTH\"}" "$BASE/api/v2/borrows" | jq '.memories[0]'

# 5. 删除 Alpha；关联偏好失效，失败记录可审计
curl -s $ADMIN -X DELETE "$BASE/api/v2/projects/proj-alpha" | jq '.result | {invalidatedCandidates,invalidatedMemories,failures}'
curl -s $ADMIN "$BASE/api/v2/failures?projectId=proj-alpha&reason=project_deleted" | jq '.count'
```

## 数据布局

```text
data/
  state.json       # 项目、候选、记忆、授权、会话、快照索引、失败与审计全量状态
  failures.json    # 失败原因数组（与 state.json 中 Failures 同步原子写入）
  audit.json       # 审计事件数组
  snapshots/
    merge-<snapshot-id>.json
    reject-<snapshot-id>.json
    reference-<snapshot-id>.json
    borrow-<snapshot-id>.json
    authorization-<snapshot-id>.json
```

快照文件本身是不可变 JSON；状态文件和派生 JSON 均使用临时文件、`fsync` 与
`rename` 原子替换，文件模式为 `0600`，数据目录模式为 `0700`。

## 测试覆盖

- 种子 mock 的 Alpha `2-spaces` 与 Beta `tabs` 相反；
- Gamma 新会话不继承旧项目结论，有效期过滤过期/未来项；
- v1/v2 来源看板并列展示并识别冲突；
- viewer 合并被拒、viewer 引用快照脱敏，editor/admin 快照保留来源；
- 合并同键候选时旧记忆进入 `superseded`，会话只返回最新版本；
- 跨项目借用无授权/授权过期/撤销均阻断，撤销后借用记忆失效；
- 删除项目级联失效候选、直接/来源项目记忆、授权和会话，并写入失败记录；
- JSON 状态与快照重启后可恢复；
- HTTP 路由、角色状态码、v1/v2 响应和快照文件落盘的集成测试。
