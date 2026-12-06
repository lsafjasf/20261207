# 20261207

Repository initialized for 20261207.

## 依赖升级评估工具

沿传递依赖定位模块、权限与运行时风险，评估各仓库升级到 Go 1.24 标准库的可行性。
直接依赖兼容不代表传递依赖安全，评估沿完整依赖闭包逐层检查。

### 用法

```bash
# 评估全部仓库：生成受影响应用集合，持久化锁文件/回退点/回执/历史快照
python3 -m depupgrade.cli evaluate

# 可追溯查询阻塞项（含传递依赖路径）
python3 -m depupgrade.cli query [--repo billing]

# 运行测试
python3 -m unittest discover -s tests -v
```

### 目录

- `mock/` 本地 mock 数据：模块注册表、仓库清单、升级冲突结果
- `depupgrade/` 评估引擎：依赖图解析、评估、持久化、CLI
- `artifacts/locks/` 各仓库锁文件（升级失败的仓库保留旧锁文件）
- `artifacts/rollback/` 回退点（锁文件更新前的副本）
- `artifacts/receipts/` 每次评估的回执 JSON
- `artifacts/snapshots/` 历史快照，含受影响应用集合，供核对失败记录
