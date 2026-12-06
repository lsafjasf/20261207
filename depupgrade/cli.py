# 命令行入口：evaluate 执行升级评估并持久化，query 输出可追溯阻塞项。

from __future__ import annotations

import argparse
import json
import sys
from pathlib import Path

from .evaluate import evaluate_all
from .graph import Registry
from .persist import persist_evaluation, persist_snapshot

ROOT = Path(__file__).resolve().parent.parent


def _load_mock(mock_dir):
    mock_dir = Path(mock_dir)
    registry = Registry.load(mock_dir / "registry.json")
    repos = json.loads((mock_dir / "repos.json").read_text(encoding="utf-8"))["repos"]
    conflicts = json.loads((mock_dir / "conflicts.json").read_text(encoding="utf-8"))[
        "results"
    ]
    return registry, repos, conflicts


def cmd_evaluate(args):
    registry, repos, conflicts = _load_mock(args.mock_dir)
    evaluations, affected = evaluate_all(registry, repos, conflicts)
    for ev in evaluations:
        persist_evaluation(args.artifacts_dir, ev)
    snapshot_path = persist_snapshot(args.artifacts_dir, evaluations, affected)

    print("升级目标: " + registry.target)
    print("受影响应用集合: " + (", ".join(affected) if affected else "(无)"))
    for ev in evaluations:
        line = "  [{status}] {repo} 闭包={n} 权限={p} 风险={r}".format(
            status=ev["status"],
            repo=ev["repo"],
            n=ev["closure_size"],
            p="/".join(ev["permissions"]) or "-",
            r="/".join(ev["runtime_risks"]) or "-",
        )
        print(line)
    print("历史快照: " + str(snapshot_path))
    return 0


def cmd_query(args):
    registry, repos, conflicts = _load_mock(args.mock_dir)
    evaluations, affected = evaluate_all(registry, repos, conflicts)
    selected = [e for e in evaluations if not args.repo or e["repo"] == args.repo]
    if not selected:
        print("未找到仓库: " + args.repo, file=sys.stderr)
        return 1
    for ev in selected:
        print("仓库 {repo} -> {target} 状态={status}".format(**ev))
        for b in ev["blockers"]:
            kind = "直接依赖" if b["direct"] else "传递依赖"
            print("  阻塞: {m}@{v} ({kind}) {reason}".format(
                m=b["module"], v=b["version"], kind=kind, reason=b["reason"]))
            for p in b["paths"]:
                print("    路径: " + " -> ".join(p))
        for c in ev["conflicts"]:
            print("  冲突: {m}@{v} [{stage}] {detail}".format(
                m=c["module"], v=c["version"], stage=c["stage"], detail=c["detail"]))
        if not ev["blockers"] and not ev["conflicts"]:
            print("  无阻塞项")
    return 0


def main(argv=None):
    parser = argparse.ArgumentParser(prog="depupgrade", description="依赖升级评估工具")
    parser.add_argument("--mock-dir", default=str(ROOT / "mock"))
    parser.add_argument("--artifacts-dir", default=str(ROOT / "artifacts"))
    sub = parser.add_subparsers(dest="command", required=True)

    p_eval = sub.add_parser("evaluate", help="评估全部仓库并持久化锁文件/回执/快照")
    p_eval.set_defaults(func=cmd_evaluate)

    p_query = sub.add_parser("query", help="可追溯查询阻塞项")
    p_query.add_argument("--repo", help="只查询指定仓库")
    p_query.set_defaults(func=cmd_query)

    args = parser.parse_args(argv)
    return args.func(args)


if __name__ == "__main__":
    sys.exit(main())
