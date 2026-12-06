# 视觉说明失真复核服务（Visual Hint Watch）

截图更新后，按**区域指纹**判断哪些视觉说明（hint）已经失真。仅使用 Go 1.24
标准库实现，无第三方依赖：本地 mock 生成两版控制台截图并注入细微布局/颜色差异，
服务按角色控制处理接口，人工忽略理由与旧说明校验后投递为 JSON 文件。

## 核心规则

- 颜色与结构指纹**分离计算、分离判定**：颜色变化或结构变化任一命中即判定提示失效。
- 整体相似度只作为参考字段写入报告，**不参与结论**，避免高相似度掩盖局部失真。
- 结构信号由 48×24 边缘网格 RMS 距离、`edgeHash` 精确比对与包围盒几何位移组成，
 可捕获 4px/8px 级细微布局漂移；空白格子不会稀释局部变化。
- 颜色信号取区域平均 RGB 欧氏距离，阈值 22；徽标绿变红、按钮蓝变青均稳定命中。
- 说明更新失败时**保留旧提示文本**，仅把状态标记为 `expired` 并记录错误原因。

## 目录结构

```
main.go                      CLI 入口：demo / serve / export
internal/mock/               标准库 image 绘制两版截图与差异注入
internal/fingerprint/        颜色直方图 + 边缘结构网格指纹
internal/compare/            区域级颜色/结构/几何/像素四路信号联合判定
internal/hints/              提示状态机、人工决策、mock 描述服务、JSON 投递
internal/server/             基于 X-Role 的权限中间件与 HTTP 接口
internal/workflow/           串联扫描→stale 派生→人工决策的演示流程
artifacts/                   scan-report.json 与 visual-hint-review.json
```

## 快速开始

```bash
go test ./...              # 单元测试（含 -race 竞态检测）
go run . demo              # 完整演练，输出两份 JSON 产物
go run . serve -addr :8080 # 启动 HTTP 服务
go run . export -out x.json# 仅投递复核 JSON
```

## HTTP 接口与权限

角色通过请求头 `X-Role: viewer|reviewer|admin` 传递，未识别角色按最低权限处理。

| 方法与路径 | 最小角色 | 说明 |
| --- | --- | --- |
| `GET  /api/health` | 公开 | 健康检查 |
| `GET  /api/changes` | viewer | 并排返回各区域旧/新包围盒、距离信号与提示状态 |
| `GET  /api/hints` | viewer | 查看全部提示状态 |
| `POST /api/hints/ignore` | reviewer | 提交人工忽略（reason 必填），校验旧说明并留档 |
| `POST /api/hints/update` | reviewer | 提交更新；故障时保留旧提示并标记 expired |
| `POST /api/export` | viewer | 把复核结果投递到指定 JSON 路径 |

处理接口示例：

```bash
curl -X POST -H "X-Role: reviewer" -H "Content-Type: application/json" \
  -d '{"hintId":"hint-status-badge","reason":"真实状态变化，确认忽略"}' \
  localhost:8080/api/hints/ignore
```

## 提示状态机

`active → stale → ignored | updated | expired`

- `stale`：区域指纹命中颜色或结构变化，原视觉主张失效。
- `ignored`：人工确认忽略，理由与旧说明校验结果随决策留档。
- `updated`：描述服务更新成功，`versionBound` 重绑到新版本。
- `expired`：描述服务更新失败，旧说明原样保留，仅标记过期。

## 演练注入的差异

| 区域 | 注入差异 | 判定 |
| --- | --- | --- |
| topbar | 导航内部 4px 漂移 | structure |
| status-badge | 绿色徽标变红 | color |
| hero-title | 下移 8px、副标题加宽 | structure |
| cta-primary | 蓝变青、位移并缩窄 8px | both（更新故障→expired） |
| feature-card | 卡片内部 4px 漂移 | structure |
| footer | 无变化 | none |
