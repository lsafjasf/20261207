# 20261207

Repository initialized for 20261207.

## 代码所有权服务（Go 1.24，仅标准库）

根据提交历史、目录结构与角色版本计算目录负责人候选人；组织调整后旧负责人自动降权；
人工覆盖与有效期按版本落到本地 JSON；覆盖到期后重新计算候选人，并核对历史快照与差异范围。

### 设计要点

- 候选人打分 = `0.5*提交活跃度 + 0.3*目录亲和 + 0.2*角色权重`
  - 提交活跃度按 180 天半衰期做时间衰减，再按目录内总量归一化
  - 目录亲和 = 命中该目录（含子目录）的提交中，精确落在目标目录的比例
  - 角色取当前时点已生效的最新版本；未来版本不参与
- 旧负责人自动降权：最新角色为 `former_owner` 且历史版本曾任 `maintainer/tech_lead` 时，
  角色权重再乘 `DemotionFactor=0.5`，候选人中以 `demoted:true` 标出
- 保留置信度：仅对存在校验记录的用户返回，按校验新鲜度（365 天半衰期）与快照稳定性计算
- 人工覆盖：带 `expiresAt` 有效期，写入 `data/overrides.json`，每版另存
  `data/overrides.v<N>.json` 归档；原子写（tmp + rename）
- 覆盖到期：`recompute` 标记为 `expired`，重算候选人，生成前后对比快照，
  保存到 `data/snapshots.json` 与 `data/snapshots/<id>.json`
  - 差异范围：每个候选人的分数漂移 `delta`、排名变化 `rankDelta` 与 `maxDelta`
  - 榜首换人或 `maxDelta` 超过阈值（默认 `0.25`）时 `needsReview=true`，须人工复核
  - 复核结论 `renew`（续期）或 `reject`（放弃覆盖，回归计算结果）

### 本地 mock 数据

`mock/` 下三个 JSON 提供多人贡献记录、角色版本与校验记录：

- `mock/contributions.json`：路径、用户、提交数、最后提交时间
- `mock/roles.json`：用户角色、生效时间与版本号
- `mock/verification.json`：用户校验时间与累计快照数

### 运行

```bash
go run . -addr :8080 -mock mock -data data
# 模拟时间流逝以验证有效期：
go run . -clock-offset 2h
```

### HTTP 接口

- `GET  /healthz` 健康检查
- `GET  /v1/candidates?path=internal/billing` 重算候选人（忽略覆盖）
- `GET  /v1/owners?path=internal/billing` 当前生效负责人（覆盖优先，过期标 needsReview）
- `GET  /v1/overrides` 列出全部人工覆盖与当前版本
- `POST /v1/overrides` 新建覆盖 `{path,user,reviewer,reason,ttlHours}`
- `POST /v1/overrides/recompute` 到期重算并写快照 `{path}`
- `POST /v1/overrides/review` 复核 `{path,status:renew|reject,note,expiresAt}`
- `GET  /v1/snapshots` 列出重算快照
- `GET  /v1/snapshots/{id}` 查看单个快照（前后候选与差异范围）

### 测试

```bash
go test ./...
```

覆盖降权逻辑、保留置信度、角色版本选择、覆盖到期重算、快照差异与 HTTP 全链路。
