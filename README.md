# ADR Service（架构决策记录服务）

仅使用 Go 1.24 标准库实现的架构决策记录（ADR）HTTP 服务，数据以 JSON 文件
原子写入本地数据目录，无任何第三方依赖。

## 能力与需求映射

- 背景、备选方案、后续影响：每个决策版本包含 `context`、`options`、`consequences`。
- 按决策版本维护关系图：`GET /graph` 返回所有版本节点与 `revision`/`references` 边。
- 可分段执行的操作服务：操作由多个步骤组成，可逐段执行、失败重试、前置步骤阻塞。
- 替代方案比较：`GET /decisions/{id}/comparison` 汇总各选项分段操作的处理状态。
- 人工结论与废弃原因按批次记录：`POST /batches` 接收 JSON 批次，逐项处理并持久化。
- 引用旧决策必须显示状态：`GET /decisions/{id}/references` 返回被引用决策当前状态。
- 回滚不删除历史理由：回滚生成新版本，完整保留旧版本与全部历史事件、差异范围。
- 本地 mock 构造方案摘要：`internal/mocksummary` 纯本地生成确定性摘要，无外部调用。
- 废弃决策仍可通过历史链接访问：`/decisions/{id}/history` 与旧版本接口始终可读。
- 保留差异范围、处理状态与失败记录：版本差异 `diffs`、批次 `failureLog`、步骤 `attempts/error`。

## 运行

```bash
go run ./cmd/adr-service -addr :8080 -data ./data
# 也可用环境变量 ADR_ADDR、ADR_DATA_DIR
```

数据目录下的 JSON 文件：`decisions.json`、`batches.json`、`operations.json`，
均通过临时文件 + rename 原子写入，服务重启后自动加载。

## 测试

```bash
go test ./...
go test -race ./...
```

## 决策生命周期

`proposed` → `accepted` →（可多次 `revised`）→ `superseded`/`deprecated`。
废弃后的决策拒绝再修改，但历史版本、历史事件与关系图链接全部保留。

## HTTP 接口

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| POST | `/decisions` | 创建决策（首版本，自动生成 mock 摘要） |
| GET | `/decisions` | 列出全部决策 |
| GET | `/decisions/{id}` | 获取决策聚合（版本 + 历史） |
| PUT | `/decisions/{id}` | 追加新版本，记录字段级差异 |
| POST | `/decisions/{id}/rollback` | 回滚到旧版本内容（生成新版本，不删历史） |
| POST | `/decisions/{id}/deprecate` | 废弃决策，必须带 `reason` |
| GET | `/decisions/{id}/history` | 历史链接，废弃决策仍可访问 |
| GET | `/decisions/{id}/versions/{version}` | 读取任一不可变版本 |
| GET | `/decisions/{id}/references` | 引用视图，含被引用决策当前状态 |
| GET | `/decisions/{id}/comparison` | 替代选项分段操作对比 |
| GET | `/graph` | 全量版本关系图 |
| POST | `/batches` | 提交 JSON 批次（`conclude`/`deprecate`） |
| GET | `/batches`、`/batches/{id}` | 批次查询，含失败记录 |
| POST | `/operations` | 为某选项创建分段操作 |
| GET | `/operations/{id}` | 查询操作及各段状态、失败信息 |
| POST | `/operations/{id}/steps/{step}/run` | 执行单个分段，可对失败段重试 |

批次示例见 `examples/batch.json`，提交方式：

```bash
curl -X POST localhost:8080/batches \
  -H 'Content-Type: application/json' \
  --data @examples/batch.json
```

## 目录结构

```
cmd/adr-service/        服务入口
internal/adr/           领域模型、决策生命周期、批次、分段操作、关系图
internal/httpapi/       Go 1.24 ServeMux 路由与 JSON handler
internal/mocksummary/   本地 mock 方案摘要器
internal/store/         JSON 文件原子读写
examples/batch.json     批次输入示例
```
