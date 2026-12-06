# 20261207

Repository initialized for 20261207.

## VQA 区域证据服务（Go 1.24，仅标准库）

视觉问答服务：每条结论绑定到**区域 + 对象版本 + 时间**，任务接口带阶段状态并支持悬停定位；人工否定与旧区域引用在 JSON 文件中留档；对象移动后旧坐标立即失效，答案在同一对象上重新生成（绝不用相似颜色对象替代原证据），并保留任务状态、处理状态与调用方。

### 运行

```sh
go run ./cmd/vqaserver          # 默认 :8080，留档目录 data/archive
# VQA_ADDR=:9000 VQA_ARCHIVE_DIR=/path/to/archive go run ./cmd/vqaserver
```

### Mock 场景

- `street`（遮挡）：`person-1` 被 `car-1` 部分遮挡；两辆同色 `car` 多实例。
- `desk`（多实例）：两个红色 `cup` 加一个红色 `book` 干扰项，`laptop-1` 遮挡 `book-1`。

### API

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/scenes` / `/api/scenes/{id}` | 场景列表 / 详情 |
| GET | `/api/scenes/{id}/hover?x=&y=` | 悬停定位：返回最上层对象及被遮挡对象 |
| POST | `/api/scenes/{id}/objects/{objID}/move` | 移动对象（版本 +1，旧区域失效并触发答案重生成） |
| POST | `/api/tasks` | 创建任务 `{scene_id, question, caller}`，经 queued→analyzing→grounding→completed |
| GET | `/api/tasks` / `/api/tasks/{id}` | 任务列表 / 详情（含阶段历史与答案证据） |
| POST | `/api/tasks/{id}/reject` | 人工否定 `{reviewer, reason}`，留档后自动重生成 |
| POST | `/api/tasks/{id}/regenerate` | 手动重生成答案 |
| GET | `/api/regions/{id}` | 区域及其失效状态 |
| GET | `/api/archive/rejections.json` / `/api/archive/stale_refs.json` | 留档记录 |

### 关键规则

- 答案结构含 `region_id`、`object_id`、`object_version`、`answered_at`，证据可溯源。
- 对象移动 → 区域失效 → 旧答案置 `stale` 并写入 `stale_refs.json` → 基于**同一对象 ID** 重生成，新区域绑定新版本；任务 `status`、`processing_state`、`caller` 不变。
- 多实例问题需用“左/右”消歧，否则返回 `clarification_needed`；重生成只认原对象，同色干扰项永远不作为替代证据。

### 测试

```sh
go test ./...
```
