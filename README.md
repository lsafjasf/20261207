# Stepsnap · 录屏转本地操作说明

Stepsnap 是一个只依赖 Go 1.24 标准库的本地 Web 服务。它把带时间戳和鼠标轨迹的屏幕录制识别为动作阶段，生成带步骤截图的说明草稿；审批人可以逐项保存、确认、删除步骤或替换截图，校验时间戳、鼠标轨迹和说明版本后，将结果归档为独立 JSON 文件。

## 快速开始

```bash
go run . -addr 127.0.0.1:8080 -data ./data
```

打开 <http://127.0.0.1:8080>。首次启动会自动生成两段本地 mock 录屏、一份待审批草稿、一份历史快照和失败记录。

可选环境变量：

```bash
STEPSNAP_ADDR=127.0.0.1:8080
STEPSNAP_DATA=./data
```

## 工作流

1. 选择左侧录屏，查看按画面变化分段生成的操作阶段。
2. 在“分步审批”中编辑标题、说明和时间戳，替换截图或删除步骤。
3. 每张步骤卡片点击“确认本步”，或使用“全部确认”逐项完成审批。
4. 运行校验：说明版本、步骤时间戳、鼠标轨迹、截图落盘、敏感遮挡、重复步骤和审批状态必须通过。
5. 点击“校验并归档”，服务写入 `data/archives/<recording>-v<version>.json`。
6. 在“历史快照”查看旧版本或下载 JSON；在“失败记录”核对失败尝试与审计信息。

## 内置 mock 场景

- `供应商付款审批录屏`：包含 14 帧、4 次点击、一次窗口移动，以及“确认提交”的重复点击。
- `账号手机号变更录屏`：包含手机号和邮箱敏感区域，首次启动时已归档为 v1 历史快照。

识别器按归一化画面签名分段，帧的窗口偏移不参与签名，因此窗口重排不会生成新步骤。相同语义动作会合并为一个步骤，`actionTimesMs` 保留全部原始点击时间戳，`mergedCount` 标明合并次数。

## 敏感遮挡

- mock 截图中的 `sensitiveRegions` 会以斜纹色块遮挡。
- OCR 文本中的邮箱、手机号和长账号会自动替换为遮挡标记。
- 上传替换截图时，服务会按原步骤的敏感区域重新绘制遮挡，再保存为本地 PNG。

## 本地数据

```text
data/
  state.json               # 录屏、审批草稿、索引与审计状态
  screenshots/             # 步骤截图（SVG 或替换后的 PNG）
  archives/                # 每个归档版本的独立 JSON
```

归档 JSON 包含 `recording` 摘要、`instructionVersion`、`steps`、截图引用、点击时间戳、鼠标证据、遮挡区域及完整校验结果。重复归档同一草稿会被拒绝并记录失败，历史文件不会被覆盖。

## 测试

```bash
go test ./...
go vet ./...
```

测试覆盖：

- 窗口偏移不新增阶段、重复点击合并后保留时间戳；
- 敏感 OCR 脱敏与截图遮挡；
- 分步确认、版本校验、归档 JSON 落盘；
- 重复归档失败审计；
- 步骤编辑、删除、截图替换与重新遮挡。

## HTTP API

| 方法 | 路径 | 用途 |
| --- | --- | --- |
| `GET` | `/api/overview` | 工作台聚合数据与统计 |
| `GET` | `/api/recordings/{id}` | 录屏、当前草稿与历史版本 |
| `POST` | `/api/recordings/{id}/analyze` | 重新识别并生成新版本草稿 |
| `PATCH` | `/api/drafts/{id}/steps/{stepId}` | 编辑步骤标题、说明和时间戳 |
| `DELETE` | `/api/drafts/{id}/steps/{stepId}` | 删除步骤并重排顺序 |
| `POST` | `/api/drafts/{id}/steps/{stepId}/screenshot` | 以 multipart 字段 `screenshot` 替换截图 |
| `POST` | `/api/drafts/{id}/steps/{stepId}/review` | 确认或撤销确认单个步骤 |
| `POST` | `/api/drafts/{id}/review-all` | 确认全部步骤 |
| `POST` | `/api/drafts/{id}/validate` | 校验说明 |
| `POST` | `/api/drafts/{id}/archive` | 校验并归档为 JSON |
| `GET` | `/api/archives/{id}` | 读取历史快照 |
| `GET` | `/api/archives/{id}/download` | 下载归档 JSON |
| `GET` | `/api/failures` | 失败记录 |

所有接口仅监听本地地址，页面不引用远程字体、脚本或图片。
