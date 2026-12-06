# 持久化：锁文件、回退点、回执与历史快照写入 JSON 文件。
# 升级失败的仓库保留原锁文件，仅记录失败回执，便于核对历史快照。

from __future__ import annotations

import json
from datetime import datetime, timezone
from pathlib import Path


def _write_json(path, data):
    path.parent.mkdir(parents=True, exist_ok=True)
    text = json.dumps(data, ensure_ascii=False, indent=2) + "\n"
    path.write_text(text, encoding="utf-8")


def _read_json(path):
    return json.loads(path.read_text(encoding="utf-8"))


def persist_evaluation(artifacts_dir, evaluation, now=None):
    # 持久化单个仓库的评估结果，返回回执内容。
    now = now or datetime.now(timezone.utc)
    stamp = now.strftime("%Y%m%dT%H%M%SZ")
    repo = evaluation["repo"]
    artifacts = Path(artifacts_dir)
    lock_path = artifacts / "locks" / (repo + ".lock.json")
    rollback_path = artifacts / "rollback" / (repo + ".rollback.json")
    receipt_path = artifacts / "receipts" / (repo + "." + stamp + ".receipt.json")

    receipt = {
        "repo": repo,
        "target": evaluation["target"],
        "status": evaluation["status"],
        "at": now.isoformat(),
        "blockers": [b["module"] for b in evaluation["blockers"]],
        "conflicts": evaluation["conflicts"],
    }

    if evaluation["status"] == "failed":
        # 升级失败：保留旧锁文件，回执记录失败详情供核对历史快照。
        receipt["lock_file"] = str(lock_path)
        receipt["lock_kept"] = lock_path.exists()
        receipt["action"] = "kept_previous_lock"
    else:
        if lock_path.exists():
            _write_json(rollback_path, _read_json(lock_path))
            receipt["rollback_point"] = str(rollback_path)
        lock = {
            "repo": repo,
            "go": evaluation["target"],
            "generated_at": now.isoformat(),
            "modules": evaluation["modules"],
        }
        _write_json(lock_path, lock)
        receipt["lock_file"] = str(lock_path)
        receipt["action"] = "lock_updated"

    _write_json(receipt_path, receipt)
    return receipt


def persist_snapshot(artifacts_dir, evaluations, affected, now=None):
    # 追加一份历史快照，记录本次评估全集与受影响应用集合。
    now = now or datetime.now(timezone.utc)
    stamp = now.strftime("%Y%m%dT%H%M%SZ")
    snapshot = {
        "at": now.isoformat(),
        "affected_apps": affected,
        "repos": {
            e["repo"]: {
                "status": e["status"],
                "blockers": [b["module"] for b in e["blockers"]],
                "conflicts": len(e["conflicts"]),
            }
            for e in evaluations
        },
    }
    path = Path(artifacts_dir) / "snapshots" / (stamp + ".snapshot.json")
    _write_json(path, snapshot)
    return path
