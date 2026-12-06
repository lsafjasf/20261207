# Image Region Rebinding Service

当同一张图片被裁剪、缩放、旋转或重新编码后，旧版本上的识别区域可能已经
指向错误内容。本服务（Go 1.24，仅标准库）按图像哈希、坐标变换和版本号把
区域重新绑定到当前图，并保留可追溯的执行证据。

## 核心语义

- **双哈希定位**：SHA-256 内容哈希区分字节级版本；8x8 平均感知哈希衡量
  像素级相似度，重编码后仍保持稳定。
- **可验证的变换检测**：支持重编码、缩放、90/180/270 度旋转和裁剪；每个
  候选变换都要用采样像素相似度核对，核对失败返回 `unknown`，绝不猜测。
- **无法映射即失效，不漂移**：裁剪中被移除或部分覆盖的区域标记为
  `invalid`，旧矩形原样保留在快照历史里，等待人工确认；已失效区域不会因
  后续版本恰好可映射而自动复活。
- **模型只补未锁定部分**：本地确定性 mock 识别器仅对未锁定且失效的区域
  给出候选；锁定区域完全不调用模型。识别失败写入 `failures.jsonl`。
- **可追溯执行**：每次重绑定产出 JSON 报告（原图/当前图哈希、感知距离、
  变换、逐区域差异），原子投递到 outbox；区域每次状态变化追加不可变快照。

## 目录结构

| 路径 | 职责 |
| --- | --- |
| `internal/imaging` | 编解码、内容/感知哈希、变换检测、坐标映射 |
| `internal/registry` | 图像版本、区域、快照与失败记录的 JSON 持久化 |
| `internal/imagestore` | 各版本图像字节的磁盘仓库 |
| `internal/mockmodel` | 确定性本地 mock 识别器与失败 JSONL |
| `internal/mockdata` | 重编码/缩放/旋转/裁剪本地样本生成 |
| `internal/rebind` | 重绑定引擎、差异报告、outbox 投递、人工确认 |
| `internal/httpsvc` | 标准库 `net/http` JSON API |
| `cmd/server` | HTTP 服务入口 |
| `cmd/demo` | 端到端演示，含失败记录与历史快照核对 |

## 运行

```bash
go test ./...
go run ./cmd/demo
go run ./cmd/server -addr :8080 -data data/server
```

## HTTP API

- `POST /v1/images?id=<id>`：上传首版本（原始字节或 `multipart/form-data`）
- `POST /v1/images/{id}/versions`：上传新版本并触发重绑定，返回差异报告
- `POST /v1/images/{id}/regions`：在指定版本上创建区域
- `POST /v1/images/{id}/regions/{rid}/lock`：锁定/解锁区域
- `POST /v1/images/{id}/regions/{rid}/confirm`：人工确认失效区域
- `GET /v1/images`、`GET /v1/images/{id}`、`GET /health`
