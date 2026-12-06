# 20261207

## Task-Local Memory Service (Go 1.24, standard library only)

A long-running task service that carries relevant facts across model turns,
forgets irrelevant content, survives process restarts, and rejects writes from
late subtasks. It uses only the Go standard library (`go 1.24`, no external
dependencies).

### Requirements mapping

| Requirement | Where it lives |
| --- | --- |
| Facts persist across turns; irrelevant content is not remembered | `internal/memory` — `KindFact` entries are retained, `KindNoise` is recorded as `ephemeral` in history but never compacted |
| Compaction checkpoints | `Store.compactLocked` (`internal/memory/lifecycle.go`) folds facts into a versioned `Checkpoint` with citation sources once `CompactionThreshold` is reached |
| Versioned responses that show citation sources | `internal/server/http.go` — every response carries `service_version`, `go_version`, `schema_version`; task views include `citations` |
| Restart recovery validated then delivered to a JSON file | `internal/persistence` — SHA-256 checksummed envelope; `Service.Recover` validates before `DeliverRecovery` writes `recovery.json` |
| Local memory cleaned after task completion per policy | `Store.Complete` + `Store.Sweep` — retention window, then archive + tombstone |
| Late subtasks cannot rewrite finished/swept tasks | `Store.Submit` returns `late_rejected` (HTTP 409); swept tasks return tombstone (HTTP 410) and are never recreated |
| Local mock supplies duplicate messages while keeping run number, status, snapshots | `internal/mock` rewinds to a new run and replays the same `msg_id`s; history keeps each status and a state snapshot |

### Layout

- `internal/memory` — task-local store, entries, compaction checkpoints, history, tombstones, retention policy.
- `internal/persistence` — versioned, checksummed snapshot envelope, atomic writes, recovery/archive JSON delivery.
- `internal/mock` — deterministic in-memory message source with rewind/replay (duplicate delivery) and run numbers.
- `internal/server` — service orchestration and the versioned HTTP API.
- `cmd/taskmemory` — `demo` mode (full lifecycle incl. simulated restart) and `serve` mode (HTTP server).

### Run it

```sh
go test ./...                 # unit + integration tests (also try -race)
go vet ./...
go run ./cmd/taskmemory -mode demo
go run ./cmd/taskmemory -mode serve -addr 127.0.0.1:8080
```

### HTTP API

- `GET  /healthz` — versioned health envelope.
- `POST /v1/messages` — submit one message (`fact`/`noise`); late writes return `409`.
- `POST /v1/mock/ingest` — pull and submit the next local mock message.
- `POST /v1/mock/rewind` — advance the mock producer run and replay duplicates.
- `GET  /v1/tasks` — live task IDs.
- `GET  /v1/tasks/{id}` — task state plus checkpoint citation sources; swept tasks return `410`.
- `GET  /v1/tasks/{id}/history` — per-message processing statuses and snapshots.
- `POST /v1/tasks/{id}/complete` — mark a task complete; further writes are rejected.
- `POST /v1/sweep` — apply the retention policy; archived tasks are delivered to `archive.json`.

### Durability and integrity

The checkpoint is a JSON envelope (`envelope_version`, `schema_version`,
`saved_at`, `checksum`, `payload`). The checksum is SHA-256 over the canonical
body excluding the checksum itself. Writes go through a temp file + atomic
rename. On restart, a checksum mismatch aborts recovery instead of loading
corrupt data; only validated state is delivered to `recovery.json`.

### Generated files (default `artifacts/runtime/`, git-ignored)

- `checkpoint.json` — durable, checksummed full-state snapshot.
- `recovery.json` — validated recovered state delivered after a restart.
- `archive.json` — completed tasks delivered after the retention sweep.
