# 升级评估：沿传递依赖闭包定位阻塞模块、聚合权限与运行时风险。

from __future__ import annotations

from .graph import resolve_closure


def evaluate_repo(registry, repo, conflict_results):
    # 评估单个仓库升级到目标版本的可行性与风险。
    closure = resolve_closure(registry, repo["requires"])

    blockers = []
    permissions = set()
    runtime_risks = set()
    for module, entry in sorted(closure.items()):
        info = registry.version_info(module, entry["version"])
        permissions.update(info.get("permissions", []))
        runtime_risks.update(info.get("runtime_risks", []))
        if not info.get("go1.24_compatible", False):
            blockers.append(
                {
                    "module": module,
                    "version": entry["version"],
                    "reason": info.get("blocked_reason", "unknown"),
                    "direct": any(len(p) == 1 for p in entry["paths"]),
                    "paths": entry["paths"],
                }
            )

    conflict = conflict_results.get(repo["name"], {"status": "ok"})
    failed = conflict.get("status") != "ok"

    return {
        "repo": repo["name"],
        "target": registry.target,
        "from_go": repo["go"],
        "status": "failed" if failed else ("blocked" if blockers else "ready"),
        "closure_size": len(closure),
        "permissions": sorted(permissions),
        "runtime_risks": sorted(runtime_risks),
        "blockers": blockers,
        "conflicts": conflict.get("failures", []),
        "modules": {
            mod: entry["version"] for mod, entry in sorted(closure.items())
        },
    }


def evaluate_all(registry, repos, conflict_results):
    # 评估全部仓库，返回评估列表与受影响应用集合。
    evaluations = [evaluate_repo(registry, r, conflict_results) for r in repos]
    affected = sorted(
        e["repo"] for e in evaluations if e["blockers"] or e["conflicts"]
    )
    return evaluations, affected
