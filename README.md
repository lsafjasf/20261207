# 20261207

Repository initialized for 20261207.

## 会话索引重建服务（Go 1.24，仅标准库）

重建会话索引前核对消息、分支、附件引用与摘要版本，输出带来源标注的重建清单。

### 运行

```sh
go run ./cmd/server -data-dir runtime -addr :8080
```

### 接口

- `GET /manifest` — 生成重建清单：缺失项、受影响会话及来源（store / 本地 mock 回放的不完整分支）。
- `POST /rebuild?batch_size=N` — 分批重建索引；每批次的回退点与校验结果写入 `batches/batch-N.json` 与 `batches/rollback-N.json`；任一批次失败则继续使用旧索引。
- `GET /batches` — 查看批次记录。
- `GET /index` — 查看当前生效索引。
- `POST /sessions` — 写入会话；`new_structure: true` 的写入在写入闸门关闭时被拒绝。
- `POST /migrate` — 迁移（核对角色权限与来源）；迁移失败时禁止开放新结构写入，决策记入审计日志。
- `GET /gate` — 查看写入闸门状态与审计。

### 行为保证

- 删除内容以墓碑标记，备份时剔除，恢复备份不会带回已删除内容。
- 索引原子替换：只有全部批次校验通过才切换新索引。

### 测试

```sh
go test ./...
```
