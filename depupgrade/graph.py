# 传递依赖图解析。直接依赖兼容不代表传递依赖安全，必须沿闭包逐层检查。

from __future__ import annotations

import json
from pathlib import Path


class Registry:
    # 模块注册表：记录每个模块版本的 go1.24 兼容性、权限与运行时风险。

    def __init__(self, data):
        self.target = data.get("target", "go1.24")
        self.modules = data.get("modules", {})

    @classmethod
    def load(cls, path):
        return cls(json.loads(Path(path).read_text(encoding="utf-8")))

    def version_info(self, module, version):
        try:
            return self.modules[module]["versions"][version]
        except KeyError:
            raise KeyError(f"注册表中未找到模块 {module}@{version}") from None


def resolve_closure(registry, requires):
    # 解析传递依赖闭包，返回 {module: {"version", "paths"}}。
    # paths 记录从仓库直接依赖到该模块的全部可追溯路径。
    closure = {}
    stack = [(mod, ver, [mod]) for mod, ver in sorted(requires.items())]
    while stack:
        module, version, path = stack.pop()
        info = registry.version_info(module, version)
        entry = closure.setdefault(module, {"version": version, "paths": []})
        if path not in entry["paths"]:
            entry["paths"].append(path)
        for dep_mod, dep_ver in sorted(info.get("deps", {}).items()):
            existing = closure.get(dep_mod, {}).get("paths", [])
            if any(p[: len(path)] == path and dep_mod in p for p in existing):
                continue
            stack.append((dep_mod, dep_ver, path + [dep_mod]))
    return closure
