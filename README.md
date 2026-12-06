# notescribe

手写笔记符号/缩写识别与逐阶段审批服务。纯 Go 1.24 标准库实现，无第三方依赖；
人工词、原始图像引用、识别版本、失败记录和审计均以 JSON 文件落盘。

## 能力对照

- 多候选：符号与缩写（如 `w/`、`mtg`、`&`、`~`、`->`）结合上下文产生多个候选，并按领域 bigram 重排。
- 笔迹位置：每个词条保留 `bbox` 与裁剪后的局部笔迹图 `inkRegionPath`，确认后不覆盖。
- 逐阶段审批：页面阶段 `ingest -> candidate_review -> word_confirmation -> completed`，审批入口支持逐词确认。
- 批注保护：已确认词条拒绝批注回写（`409`），重新识别也跳过已确认词。
- JSON 记录：`pages.json`、`words.json`、`manual_words.json`、`failures.json`、`audit.json`，原子写（tmp + rename）。
- 权限视图：通过 `X-User-Id` 识别角色，原始图像/笔迹图、失败记录、人工词、审计按角色脱敏。
- mock 样本：内置潦草页（scribble）与中英混写页（mixed），包含不可识别乱涂的失败路径。
- 可追溯：所有写操作进入审计文件；失败记录保留来源、识别版本、处理状态和处理人。

## 角色

| 用户头 `X-User-Id` | 角色 | 权限 |
| --- | --- | --- |
| `u-viewer` | viewer | 只读，图像/笔迹/失败/人工字段脱敏 |
| `u-annotator` | annotator | 可见图像与失败记录，添加人工词、批注、处理失败、重跑识别 |
| `u-approver` | approver | annotator 全部权限 + 逐词确认、阶段推进 |
| `u-admin` | admin | 全部权限 + 审计日志 |

## 运行

```bash
go run ./cmd/notescribe -addr 127.0.0.1:8080 -data ./data
# 或用环境变量指定数据目录
NOTESCRIBE_DATA=/path/to/data go run ./cmd/notescribe
```

播种样本并演示完整流程：

```bash
scripts/demo.sh   # 默认 BASE=http://127.0.0.1:8080
```

## 主要接口

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| POST | `/api/v1/mock/seed` | 幂等播种两个 mock 页面，只补缺失词条 |
| GET | `/api/v1/pages` | 页面列表（按角色脱敏图像路径） |
| GET | `/api/v1/pages/{id}` | 页面详情：词条、失败、人工词 |
| POST | `/api/v1/pages/{id}/recognize` | 重跑识别，已确认词条保留 |
| GET | `/api/v1/pages/{id}/pending` | 逐词确认入口：待确认词条 |
| POST | `/api/v1/pages/{id}/advance` | 推进一个审批阶段 |
| POST | `/api/v1/pages/{id}/manual-words` | 新增人工词（独立 JSON + 页面补词条） |
| POST | `/api/v1/words/{id}/confirm` | 逐词确认候选 |
| POST | `/api/v1/words/{id}/annotate` | 批注回写（已确认返回 409） |
| GET | `/api/v1/failures` | 失败记录（viewer 不可见） |
| POST | `/api/v1/failures/{id}/handle` | 更新失败处理状态 |
| GET | `/api/v1/audit` | 审计日志（仅 admin） |

## 数据与测试

```bash
go test -race ./...
```

数据目录布局：

```
data/
  pages.json  words.json  manual_words.json  failures.json  audit.json
  images/      # 页面占位图与逐词笔迹裁剪图（PNG）
```
