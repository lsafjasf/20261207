# 20261207

Repository initialized for 20261207.

## skelgen — Go 1.24 标准库项目骨架生成器

纯标准库实现的骨架生成器：从本地 loopback mock 源拉取版本化模板，校验仓库
约定、依赖版本与权限边界，先展示“将要写入什么”的结果快照，再以事务方式写入，
并把生成来源与回滚清单（含旧值）留存为 JSON。

### 子命令

- `skel validate -config examples/config.json`：校验配置、`go 1.24` 版本约定、模板名与权限位边界。
- `skel plan -config ... [-out snapshot.json]`：dry-run，拉取模板并打印/落盘结果快照，不写目标目录。
- `skel apply -config ...`：事务式生成，成功后写 `.skelgen-manifest.json`（0600）与运行快照。
- `skel rollback -config ...`：按清单恢复旧值、删除本次新增文件，最后删除清单。
- `skel mock -addr 127.0.0.1:18099`：启动本地 mock 模板源（仅允许 loopback 绑定）。

### 安全护栏

- **权限边界**：mock 源只接受 loopback URL；目标写入经 `plan.SafeJoin` 校验，拒绝绝对路径、`..` 穿越与符号链接；文件/目录模式分别封顶 `0644`/`0755`。
- **修改即停**：目标文件已存在且哈希与清单基线不符时标记 `blocked`，`plan` 非零退出，`apply` 拒绝覆盖。
- **失败回滚**：任何写入失败（含 `SKELGEN_SIMULATE_FAIL_AFTER=N` 注入）都回滚本事务——新增文件删除、替换文件恢复原始字节与模式。
- **运行编号核对**：`/status` 与每次模板/diff 抓取返回单调递增 `run_no`；再次生成时编号必须严格超过清单记录。
- **模板差异**：mock 的 `/diff` 给出旧修订到当前修订的 `+/-` 行差异，快照中留存并核对 `rev_to` 与状态修订一致。

### 留存文件

- `generated/<svc>/.skelgen-manifest.json`：生成来源（mock URL、修订）、运行编号、每个文件的新旧 SHA 与替换前完整旧内容。
- `artifacts/run-snapshot.json` / `artifacts/plan-snapshot.json`：含运行证据的结果快照。

### 验证

```bash
go test ./...          # 单元 + 集成测试（含回滚、阻断、路径边界、运行编号）
bash scripts/demo.sh   # 端到端演示全部护栏，证据输出到 artifacts/
```

生成的骨架本身也是纯标准库 HTTP 服务（`net/http` 路由、`/healthz` 探针、YAML 配置与 OpenAPI 模板），`apply` 默认执行 `go build` 验证且不残留二进制。
