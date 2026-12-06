# Image Redaction Gateway

Go 1.24 标准库实现的图片入模前遮挡服务。服务按用途选择策略，保留遮挡区域、策略版本、复核历史、处理状态、权限快照和 JSON 回执；脱敏失败会阻断模型调用，人工/已复核边界不会被重新识别覆盖。

## 核心流程

1. `POST /v1/cases`：上传图片并按 `purpose` 固定当时的活动策略版本。
2. `POST /v1/cases/{id}/detect`：本地 mock 检测器识别合成标记区域，生成候选边界。
3. `POST /v1/cases/{id}/regions` 与 `PATCH /v1/cases/{id}/regions/{regionID}`：新增、调整、确认或拒绝边界。
4. `POST /v1/cases/{id}/review/confirm`：复核人确认边界。
5. `POST /v1/cases/{id}/redact`：执行真实 PNG 黑块遮挡，生成安全图片和清单。
6. `POST /v1/cases/{id}/model-calls`：仅在脱敏成功且产物校验通过后调用本地 mock 模型。
7. `POST /v1/cases/{id}/original-access`：校验 `original:access` 权限和恢复理由，写入 JSON 回执并发放下载授权；`GET /v1/cases/{id}/original?grant_id=...` 下载原图。

## 权限角色

- `viewer`：读取案件、策略和回执查询所需基础权限。
- `operator`：上传、检测、新增人工边界、执行脱敏和模型调用，也可在填写理由后申请原图。
- `reviewer`：复核、调整、确认或拒绝边界。
- `security`：原图访问、策略回滚和审计读取。
- `admin`：包含上述全部权限。

每次操作都会在案件历史和回执中保留操作人角色及其权限快照。权限由 `internal/domain/domain.go` 的角色矩阵集中定义。

## 本地 Mock 检测

`internal/detect/mock.go` 不访问网络，直接扫描 PNG 像素中的两类确定性标记：

- 品红色块表示个人信息区域，识别为 `personal_info`。
- 青绿色块表示内部标识区域，识别为 `internal_identifier`。

检测器使用连通域计算外接矩形，再由策略的 `padding` 扩展并裁剪到图片边界。测试夹具由 `internal/imaging/fixture.go` 生成，不依赖外部图片或第三方库。

## 持久化文件

启动参数 `--data-dir` 默认为 `./data`，首次启动自动创建：

- `cases.json`：案件当前状态、区域、脱敏清单、模型调用、原图授权和完整历史快照。
- `policies.json`：全部不可变策略版本、当前活动版本和回滚事件。
- `receipts.json`：JSON 数组形式的投递回执；原图访问回执包含操作人、角色、权限、恢复理由、授权 ID、校验和与决定。
- `originals/`：原始上传图片。
- `safe/<case-id>/<manifest-id>.png`：遮挡后的图片。
- `safe/<case-id>/<manifest-id>.manifest.json`：遮挡区域、策略版本、用途、算法和 SHA-256 清单。

JSON 文件通过临时文件、`fsync` 和原子 `rename` 写入；同一服务内用互斥锁串行化工作流。

## 快速验证

```bash
go test ./...
go test -race ./...
go vet ./...

go run ./cmd/redaction-gateway \
  --data-dir ./data \
  --addr 127.0.0.1:8080
```

服务仅使用 Go 标准库，`go.mod` 声明 `go 1.24`，没有第三方依赖。

## API 示例

先生成包含两类 mock 敏感标记的 PNG：

```bash
go run ./cmd/mockfixture -output ./sensitive.png
```

上传图片必须使用 `multipart/form-data`，字段包括 `image`、`purpose`、`actor_id`、`actor_role`：

```bash
curl -sS -X POST http://127.0.0.1:8080/v1/cases \
  -F 'image=@sensitive.png' \
  -F 'purpose=model_training' \
  -F 'actor_id=operator-1' \
  -F 'actor_role=operator'
```

后续 JSON 请求可在 body 中携带 `actor`，也可使用 `X-Actor-ID` 和 `X-Actor-Role` 请求头：

```bash
CASE_ID=<上一步返回的 id>

curl -sS -X POST "http://127.0.0.1:8080/v1/cases/$CASE_ID/detect" \
  -H 'Content-Type: application/json' \
  -d '{"actor":{"id":"operator-1","role":"operator"}}'

curl -sS -X PATCH "http://127.0.0.1:8080/v1/cases/$CASE_ID/regions/reg-xxx" \
  -H 'Content-Type: application/json' \
  -d '{"actor":{"id":"reviewer-1","role":"reviewer"},"rect":{"x":12,"y":22,"width":96,"height":56},"decision":"confirm"}'

curl -sS -X POST "http://127.0.0.1:8080/v1/cases/$CASE_ID/review/confirm" \
  -H 'Content-Type: application/json' \
  -d '{"actor":{"id":"reviewer-1","role":"reviewer"}}'

curl -sS -X POST "http://127.0.0.1:8080/v1/cases/$CASE_ID/redact" \
  -H 'Content-Type: application/json' \
  -d '{"actor":{"id":"operator-1","role":"operator"}}'

curl -sS -X POST "http://127.0.0.1:8080/v1/cases/$CASE_ID/model-calls" \
  -H 'Content-Type: application/json' \
  -d '{"actor":{"id":"operator-1","role":"operator"},"model":"local-mock-model"}'
```

原图访问必须提供非空恢复理由：

```bash
curl -sS -X POST "http://127.0.0.1:8080/v1/cases/$CASE_ID/original-access" \
  -H 'Content-Type: application/json' \
  -d '{"actor":{"id":"security-1","role":"security"},"reason":"监管复核工单 T-2026-1207"}'
```

回滚策略只切换活动版本，不会删除历史快照，也不会重置案件：

```bash
curl -sS -X POST http://127.0.0.1:8080/v1/policies/rollback \
  -H 'Content-Type: application/json' \
  -d '{"actor":{"id":"security-1","role":"security"},"version":"v1"}'

curl -sS http://127.0.0.1:8080/v1/receipts
curl -sS http://127.0.0.1:8080/v1/policies
```

## 关键不变量

- 策略版本在接入时固定到案件；脱敏清单再次记录实际使用版本。
- 重新检测只替换 `source=detector` 的候选区域；`manual` 和 `reviewed` 区域按 ID、坐标和保护标记原样保留。
- 策略要求的必需类别缺失、区域越界、图片解码或产物写入失败时，脱敏状态为 `blocked`，并返回 `422`；模型调用追加 `blocked` 记录和回执。
- 策略回滚后，旧案件仍使用原策略快照；已失败的脱敏和已阻止的模型调用不会因活动策略变化而恢复。
- 回滚保留所有策略版本、回滚事件、案件历史快照、处理状态和操作权限记录。
- 原图访问回执先写入 `receipts.json`，再更新案件授权；权限拒绝和理由缺失也有明确错误，拒绝访问同样投递审计回执。

## 测试覆盖

- `internal/detect/mock_test.go`：双标记检测、坐标和用途过滤。
- `internal/imaging/redact_test.go`：黑块像素、尺寸保持和越界拒绝。
- `internal/service/workflow_test.go`：完整入模链路、清单和历史快照。
- `internal/service/protection_test.go`：重复检测不覆盖人工/复核边界。
- `internal/service/rollback_test.go`：脱敏阻断、重试仍阻断、回滚保留快照/状态/权限/回执。
- `internal/service/access_test.go`：原图访问理由、操作人、权限和 JSON 回执。
- `internal/httpapi/*_test.go`：HTTP 全链路、状态码、multipart、下载和错误映射。
