# 20261207

Repository initialized for 20261207.

## 建筑平面图构件识别与统一图例服务

Go 1.24 标准库实现的 HTTP 服务：按图形特征识别平面图截图中的门、窗、
疏散标识，保留原坐标，支持分批逐项确认/校正，人工图例与解析图例去重
合并后持久化到 JSON 文件。

### 运行

```sh
go run . -addr :8080 -data data
```

### 行为要点

- 识别：`POST /api/drawings/{id}/recognize`，本地 mock 供给
  `standard` / `compact` / `handdrawn` 三种制图风格；特征模糊的符号
  保持 `unclassified`。
- 坐标失效：`POST /api/drawings/{id}/replace` 替换图纸后版本号递增，
  旧版本识别结果标记 `stale`，不能再进入确认批次。
- 分批确认：`POST /api/batches` 建批，
  `POST /api/batches/{id}/items/{detId}/confirm|correct` 逐项确认或改类。
- 图例合并：`POST /api/legend/merge` 将人工图例与解析图例按
  `style|label` 单元格去重，结果写入 `data/legend.json`。
- 导出拦截：`POST /api/export` 遇到合并单元格类别冲突时返回 409，
  运行编号与失败记录写入 `data/runs.json`，可经 `GET /api/runs` 核对。

### 测试

```sh
go test ./...
```
