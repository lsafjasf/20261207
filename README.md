# 20261207

# 语音留言转任务服务（voicetask）

Go 1.24、仅依赖标准库的 HTTP 服务：把语音留言转写为可分步确认的任务候选项，
保留原话、说话人与不确定性，定稿后把去重数据投递为 JSON 文件。

## 设计原则与需求落点

- **原话 / 说话人 / 不确定性全保留**：每条留言保存 `Utterance`（verbatim 原话 + 说话人 + 音频区间），
  转写版本带词级置信度与备选词（`TranscriptVersion.Uncertain`），低置信词不静默丢弃。
- **本地 mock 转写**（`internal/transcribe`）：确定性输出，注入 `accent`（口音）与 `noise_level`
  （环境噪声），产出整体/词级置信度、SNR 与近音备选词，不访问任何外部服务。
- **截止时间与负责人候选提取**（`internal/extract`）：支持"今天/明天/后天/大后天/周X/下周X/X月X日/月底"
  等中文相对日期；负责人在联系人目录中匹配，输出带理由与置信度的多个候选。
- **低置信人名不自动指派**：负责人置信度低于 `AssigneeAutoThreshold(0.8)` 时 `auto_eligible=false`，
  定稿不会自动指派；未显式确认则阻断建任务并写入失败证据。
- **分步提交、逐项确认**（`internal/pipeline/confirm.go`）：每个候选项可单独 `confirm`/`reject`，
  所有决定写入修改记录；定稿时高置信 pending 项自动通过，低置信负责人保持阻断。
- **重复语音只合并同一事项**：以"事项键（原话推导或显式指定）+ 同一说话人"为合并条件，
  不同说话人或不同事项一律新建提交。
- **三类数据去重后投递**：定稿时对音频区间、转写版本、修改记录分别去重，再原子写 JSON：
  任务落 `<out>/tasks/`，被阻断事项（含失败证据）落 `<out>/failures/`。
- **低置信联系人保留失败证据**：阻断记录包含来源原话、说话人、音频区间、全部候选及原因，
  不创建任务，证据持久化到 `failures/*.json`。

## 目录结构

```
cmd/voicetask/            服务入口（种子联系人、优雅关停）
internal/domain/          领域模型与 JSON 结构
internal/transcribe/      本地 mock 转写（口音/噪声/词级不确定性）
internal/extract/         截止时间解析、联系人候选匹配与置信度
internal/pipeline/        摄入、同事项合并、去重、逐项确认、定稿、JSON 投递
internal/httpapi/         HTTP 路由与处理函数（Go 1.24 ServeMux 方法路由）
```

## 运行与测试

```bash
go test ./...
go run ./cmd/voicetask -addr 127.0.0.1:8080 -out data/outbox
```

## HTTP 接口

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| `GET`  | `/healthz` | 健康检查 |
| `POST` | `/v1/voice-messages` | 提交一段语音留言（mock 转写 + 提取），同事项重复返回 `merged_duplicate=true` |
| `GET`  | `/v1/submissions/{id}` | 查看分步提交（原话、转写版本、候选项、修改记录） |
| `POST` | `/v1/submissions/{id}/items/{itemID}/decision` | 逐项确认/驳回 `{"confirm":true,"actor":"lead"}` |
| `POST` | `/v1/submissions/{id}/finalize` | 定稿并投递 JSON；低置信负责人未确认返回 `422` |
| `GET`  | `/v1/contacts` | 联系人目录 |
| `POST` | `/v1/contacts` | 增补联系人 |

### 请求示例

```json
{
  "audio_id": "a-001",
  "speaker": {"id": "spk-7", "name": "老周"},
  "range": {"start_ms": 0, "end_ms": 4200},
  "accent": "sichuan",
  "noise_level": 0.9,
  "pseudo_text": "请 王 明天 完成 发布 评审"
}
```

`pseudo_text` 为空格分隔的 mock 识别词序列；`accent` 与 `noise_level` 决定置信度衰减与
低置信备选词。定稿响应在成功时携带 `task`，阻断时携带 `blocked.evidences`。
