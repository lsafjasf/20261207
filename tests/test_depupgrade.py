import json
import tempfile
import unittest
from pathlib import Path

from depupgrade.evaluate import evaluate_all
from depupgrade.graph import Registry, resolve_closure
from depupgrade.persist import persist_evaluation, persist_snapshot

ROOT = Path(__file__).resolve().parent.parent
MOCK = ROOT / "mock"


def _load():
    registry = Registry.load(MOCK / "registry.json")
    repos = json.loads((MOCK / "repos.json").read_text(encoding="utf-8"))["repos"]
    conflicts = json.loads((MOCK / "conflicts.json").read_text(encoding="utf-8"))[
        "results"
    ]
    return registry, repos, conflicts


class ClosureTest(unittest.TestCase):
    def test_transitive_paths_traceable(self):
        registry, repos, _ = _load()
        billing = next(r for r in repos if r["name"] == "billing")
        closure = resolve_closure(registry, billing["requires"])
        self.assertIn("github.com/legacy/semverx", closure)
        self.assertIn(
            ["github.com/acme/store", "github.com/legacy/semverx"],
            closure["github.com/legacy/semverx"]["paths"],
        )


class EvaluateTest(unittest.TestCase):
    def test_direct_compatible_but_transitive_blocked(self):
        # 直接依赖全部兼容 go1.24，但传递依赖 semverx 阻塞升级。
        registry, repos, conflicts = _load()
        evaluations, affected = evaluate_all(registry, repos, conflicts)
        billing = next(e for e in evaluations if e["repo"] == "billing")
        self.assertEqual(billing["status"], "failed")
        blocker = billing["blockers"][0]
        self.assertEqual(blocker["module"], "github.com/legacy/semverx")
        self.assertFalse(blocker["direct"])
        self.assertEqual(affected, ["billing", "notifier"])

    def test_permissions_and_risks_aggregated(self):
        registry, repos, conflicts = _load()
        evaluations, _ = evaluate_all(registry, repos, conflicts)
        notifier = next(e for e in evaluations if e["repo"] == "notifier")
        self.assertEqual(notifier["permissions"], ["net", "syscall"])
        self.assertEqual(notifier["runtime_risks"], ["cgo", "unsafe"])


class PersistTest(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.artifacts = Path(self.tmp.name)
        registry, repos, conflicts = _load()
        self.evaluations, self.affected = evaluate_all(registry, repos, conflicts)

    def test_failed_repo_keeps_old_lock(self):
        # 预置旧锁文件，升级失败后必须原样保留。
        old_lock = {"repo": "billing", "go": "go1.22", "modules": {}}
        lock_dir = self.artifacts / "locks"
        lock_dir.mkdir(parents=True)
        (lock_dir / "billing.lock.json").write_text(
            json.dumps(old_lock), encoding="utf-8"
        )
        billing = next(e for e in self.evaluations if e["repo"] == "billing")
        receipt = persist_evaluation(self.artifacts, billing)
        kept = json.loads((lock_dir / "billing.lock.json").read_text(encoding="utf-8"))
        self.assertEqual(kept, old_lock)
        self.assertEqual(receipt["action"], "kept_previous_lock")
        self.assertTrue(receipt["lock_kept"])

    def test_ready_repo_writes_lock_and_rollback(self):
        gateway = next(e for e in self.evaluations if e["repo"] == "gateway")
        persist_evaluation(self.artifacts, gateway)
        receipt = persist_evaluation(self.artifacts, gateway)
        lock = json.loads(
            (self.artifacts / "locks" / "gateway.lock.json").read_text(encoding="utf-8")
        )
        self.assertEqual(lock["go"], "go1.24")
        self.assertIn("github.com/acme/codec", lock["modules"])
        self.assertTrue(
            (self.artifacts / "rollback" / "gateway.rollback.json").exists()
        )
        self.assertEqual(receipt["action"], "lock_updated")

    def test_snapshot_records_affected_set(self):
        path = persist_snapshot(self.artifacts, self.evaluations, self.affected)
        snapshot = json.loads(path.read_text(encoding="utf-8"))
        self.assertEqual(snapshot["affected_apps"], ["billing", "notifier"])
        self.assertEqual(snapshot["repos"]["gateway"]["status"], "ready")


if __name__ == "__main__":
    unittest.main()
