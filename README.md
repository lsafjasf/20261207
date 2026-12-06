# Render Check

一个只依赖 Go 1.24 标准库的渲染配置对账服务。它在本地 mock 桌面端与移动端样本，按设备 run 比较视口、字体和功能开关，并把异常组件写成可追溯的 JSON 快照。

## 能力

- 比较 `viewport`、`font` 与 `features`，输出逐字段 `differences`。
- 每个异常组件生成独立 JSON 快照，包含设备配置、实际/期望配置、问题截图、来源、run 编号与调用方。
- 配置变化按组件 `dependsOn` 精确重算，不影响无关组件的修订和结果。
- 人工确认的结果被锁定，后续设备报告或配置重算不会覆盖确认信息。
- 离线设备提交的 run 保持 `pending_merge`，重新同步后按运行编号顺序合并，并保留原 caller。
- 内置桌面/移动 mock 页面与确定性的 PNG 问题截图，无外部依赖。

## 启动

```bash
go run ./cmd/server -addr :8080 -data ./data
```

打开：

- `http://localhost:8080/`：渲染差异仪表盘
- `http://localhost:8080/mock/desktop`：桌面样本
- `http://localhost:8080/mock/mobile`：移动样本
- `http://localhost:8080/api/v1/state`：完整状态

运行时数据位于 `data/state.json` 与 `data/snapshots/*.json`。快照使用“不存在才创建”的发布方式，已有快照不会被覆盖。

## 初始样本

| 设备 | 平台 | 在线 | 视口 | 字体 |
| --- | --- | --- | --- | --- |
| `desktop-1` | desktop | 是 | 1440×900 @1x | Inter 16px |
| `mobile-1` | mobile | 否 | 390×844 @3x | Roboto 14px |

组件依赖：

- `hero-banner`：viewport、font、promo_banner
- `product-grid`：viewport、dense_grid
- `footer`：font、legal_links

## API

| 方法 | 路径 | 用途 |
| --- | --- | --- |
| GET | `/api/v1/state` | 设备、组件、run、结果与重算记录 |
| POST | `/api/v1/runs` | 提交设备渲染观察 |
| POST | `/api/v1/devices/{id}/offline` | 标记设备离线 |
| POST | `/api/v1/devices/{id}/sync` | 同步设备并合并待处理 run |
| POST | `/api/v1/config/changes` | 修改配置并增量重算 |
| POST | `/api/v1/results/{id}/confirm` | 人工确认并锁定结果 |
| GET | `/api/v1/snapshots` | 快照列表 |
| GET | `/api/v1/snapshots/{id}` | 读取原始快照 JSON |

### 提交离线 run

`patch` 可覆盖设备配置中的视口、字体或部分功能开关；省略时使用设备完整配置。

```bash
curl -X POST localhost:8080/api/v1/runs \
  -H 'Content-Type: application/json' \
  -d '{
    "deviceId": "mobile-1",
    "caller": "mobile-qa",
    "observations": [
      {"componentId": "hero-banner"},
      {"componentId": "product-grid"},
      {"componentId": "footer"}
    ]
  }'
```

`mobile-1` 初始离线，因此响应中的 run 是：

```json
{"status":"pending_merge","number":1,"caller":"mobile-qa","resultIds":[]}
```

重新同步后，run 变为 `merged`，但 `number` 与 `caller` 保持不变：

```bash
curl -X POST localhost:8080/api/v1/devices/mobile-1/sync \
  -H 'Content-Type: application/json' \
  -d '{"caller":"sync-operator"}'
```

### 局部配置变更

`field` 支持 `viewport`、`viewport.width`、`viewport.height`、`viewport.devicePixelRatio`、`font`、`font.family`、`font.size`、`font.weight`、`font.lineHeight`、`feature.<name>` 与 `features`。

```bash
curl -X POST localhost:8080/api/v1/config/changes \
  -H 'Content-Type: application/json' \
  -d '{"field":"feature.dense_grid","value":true,"caller":"config-operator"}'
```

响应中的 `affectedComponents` 只会包含依赖 `features.dense_grid` 的组件，当前样本中是 `product-grid`。`preservedManualResults` 列出因人工确认而跳过的结果。

### 人工确认

```bash
curl -X POST localhost:8080/api/v1/results/{result-id}/confirm \
  -H 'Content-Type: application/json' \
  -d '{"caller":"reviewer","decision":"accepted","note":"known mobile variant"}'
```

支持的 `decision` 为 `confirmed`、`accepted`、`dismissed`、`rejected`。确认后再提交同设备结果或修改配置时，该结果保持原样；再次确认同一结果返回 `409 conflict`。

## 快照结构

异常快照写入 `data/snapshots/<snapshot-id>.json`，关键字段：

```json
{
  "kind": "render-config-anomaly",
  "runNumber": 1,
  "deviceConfig": {"viewport": {"width": 390, "height": 844}},
  "actualConfig": {"font": {"family": "Roboto", "size": 14}},
  "expectedConfig": {"font": {"family": "Inter", "size": 16}},
  "differences": [{"field": "viewport.width", "expected": 1440, "actual": 390}],
  "issueScreenshot": {"url": "/mock/screenshots/mobile-1/hero-banner.png", "contentType": "image/png"},
  "source": {"kind": "device_report", "deviceId": "mobile-1", "caller": "mobile-qa", "runNumber": 1}
}
```

`render.expectedHash` 与 `render.actualHash` 可用于判断配置证据是否变化。

## 验证

```bash
go test ./...
go vet ./...
```

测试覆盖离线待合并、同步元数据保留、局部重算、人工确认保护、快照来源完整性、HTTP 仪表盘与 PNG mock 截图。
