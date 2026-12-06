# 20261207

Repository initialized for 20261207.

## gridrect

Go 1.24 标准库实现的表格识别服务。本地 mock 相机供给倾斜、反光、
局部遮挡的表格照片；服务先矫正格网再识别，逐格保留原图坐标、
可信度与证据图块，识别结果与证据全部留存为 JSON 文件。

### 运行

```sh
go build -o bin/gridrect .
./bin/gridrect -addr :8080 -data data
```

### 接口

- `POST /sessions` — 拍摄并识别整表。body: `{"rows":3,"cols":4,"cell_px":48,"angle_rad":0,"glare":true,"occlusion":true,"seed":42}`。响应逐格含 `digit`、`confidence`、`status`、`source`（原图四角坐标）、`evidence`（含 `artifact_base64` 与质量因子）。
- `GET /sessions/{id}` — 查询会话。
- `POST /sessions/{id}/cells/{row}/{col}/confirm` — 确认一格；已确认格在重拍中冻结。
- `POST /leases` — 申请资源租约。body: `{"resource":"sess-...","owner":"demo","ttl_ms":120000}`。
- `POST /sessions/{id}/reshoot` — 重拍（需 `X-Lease-Token` 头或 body `lease_token`）。只更新未确认格；角度变化后旧坐标失效并重校验，逐格 `revalidation_history` 与会话级 `reshoots` 保留差异范围（`mean/max_drift_px`）、处理状态与租约 token。
- `GET /healthz` — 健康检查。

### 持久化

- `data/sessions/<id>.json` — 识别值、坐标、证据（base64）与重校验历史。
- `data/sessions/<id>.mock.json` — mock 真值（本地样本供给用）。
- `data/evidence/<run>_r<R>c<C>.png` — 逐格证据图块。
- `data/leases.json` — 租约。

运行证据样例见 `artifacts/runs/`。
