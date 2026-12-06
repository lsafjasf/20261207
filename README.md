# 20261207 跨模态检索服务

仅使用 Go 1.24 标准库实现的图片 / 音频 / 文档统一检索服务，样本来自本地
mock 文件，无任何外部依赖。

## 设计约束如何落地

- **按模态展示，不混排**：响应分为 `hits_by_modality` 与
  `similar_hits_by_modality` 两个映射，键固定为 `image`、`audio`、
  `document`，不同模态的命中各自成组，顺序由 `model.OrderedModalities`
  固定，不会出现跨模态交错的扁平列表。
- **统一三类坐标，且保留原坐标**：`model.Coordinate` 统一承载
  时间（`temporal`，毫秒区间）、空间（`spatial`，像素/归一化包围盒）、
  文档（`document`，页码+字符偏移）坐标；加载 mock 时强制音频只能用
  时间坐标、图片只能用空间坐标、文档只能用文档坐标，输出时原样回传。
- **带回执 + JSON 快照**：每次查询生成带 `query_id`、单调 `sequence`、
  命中计数和快照路径的 `Receipt`，完整结果（含回执、关联、置信度）
  通过临时文件 + 原子重命名写入 `snapshots/` 目录；删除操作同样有
  `DeleteReceipt` 和独立快照。
- **相似词不能替代内容对应**：归一化完全相等才算 `exact`；编辑距离
  1–2 的近形词（如 `ocean`→`oceans`）标记为 `similar`，单独分组，
  回执显式记录 `similar_excluded_from_associations: true`，且相似命中
  永不参与跨模态关联计算。
- **跨模态关联与置信度**：mock 预置关联（含 `confidence`）在删除后
  自动裁剪；查询时若存在未预置的精确跨模态命中，则派生
  `content-derived` 关联（置信度 0.85），单模态命中不产生关联。
- **删除素材即更新引用**：删除资产会移除其全部证据，关联剔除悬空
  证据 ID；当关联剩余证据少于 2 条或不再跨至少两个模态时整体移除，
  受影响与被移除的关联均写入删除回执。
- **本地 mock**：`testdata/mock_samples.json` 是唯一数据源，
  `internal/mock` 在加载时校验 ID 唯一性、坐标体系、关联完整性。

## 目录结构

- `internal/model` — 模态、统一坐标、匹配分类（精确/相似、编辑距离）
- `internal/mock` — 本地 JSON 样本加载与校验
- `internal/service` — 检索、关联维护、删除级联、回执与快照
- `internal/snapshot` — 原子 JSON 快照写入
- `internal/server` — 标准库 `net/http` 接口
- `cmd/server` — 服务入口

## 运行与测试

```bash
go test ./...
go run ./cmd/server -mock testdata/mock_samples.json -snapshots snapshots -addr :8080
```

接口：

```bash
curl -X POST localhost:8080/v1/search -d '{"term":"lighthouse"}'
curl -X POST localhost:8080/v1/search -d '{"term":"ocean"}'
curl -X DELETE localhost:8080/v1/assets/img-coast-01
curl localhost:8080/v1/health
```
