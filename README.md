# 20261207

Repository initialized for 20261207.

## tempctx — 临时上下文生命周期服务（Go 1.24，仅标准库）

区分三类条目：任务草稿（`draft`，临时）、带运行证据的执行（`execution`，
按保留期限留存）、长期偏好（`preference`，永不自动清理）。

- 任务结束后临时上下文按倒计时清理；中断时暂停倒计时，恢复时从剩余有效期继续。
- 用户离开后不会自动把草稿转存为长期偏好，只能显式续期或到期清除。
- 延长申请与清理记录按批次写入 `data/` 下的 JSON 文件。
- 清理前核对操作员权限与资源租约，清理记录包含清理时间。

### 运行

```sh
go run . -demo          # 本地 mock：模拟中断、续期、权限/租约核对与定时清理
go run . -addr :8080    # HTTP 服务
go test ./...           # 单元测试
```

### HTTP 接口

- `POST /entries` 写入条目（execution 需 `evidence` 与 `retentionSeconds`）
- `POST /tasks/{task}/end` 任务结束，启动清理倒计时
- `POST /entries/{id}/extend` 延长申请（需 operator 角色）
- `POST /tasks/{task}/interrupt` / `POST /tasks/{task}/resume` 中断 / 恢复
- `POST /tasks/{task}/cleanup` 手动清理（核对权限与租约）
- `POST /leases` / `POST /leases/{id}/release` 资源租约
- `GET /tasks/{task}/entries` / `GET /events` / `POST /archive/flush`
