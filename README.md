# Review-Gated Long-Term Memory Service

This repository contains a small HTTP service that treats every proposed
long-term preference as a review candidate. A preference cannot reach active
long-term memory until a human approval record is persisted. The service uses
Go 1.24 and the standard library only; it has no module dependencies.

## Requirements Mapping

| Requirement | Implementation |
| --- | --- |
| Sensitive preferences require human review before long-term memory | `internal/service.Submit` only enqueues candidates. `Decide` is the sole path that creates a `Memory`. |
| Route review queues by sensitivity level | `domain.QueueForSensitivity` routes `low`, `medium`, and `high` to `low_sensitivity`, `medium_sensitivity`, and `high_sensitivity`. |
| Retained review items expose source and purpose | `domain.ReviewItem` and every queue/list/detail response keep top-level `source` and `purpose` fields. |
| Preserve old review comment and validity period, then archive to JSON | Replacing an active version appends a `memory_version` record to `archive.json` with `previous_review_comment`, `previous_expires_at`, and the complete superseded memory. |
| Concurrent multi-person approval produces only one valid version | A single service mutex plus a `base_version` fence makes the first approval win; all stale same-version siblings are invalidated with `409 Conflict`. |
| Rejection invalidates all related candidates | Rejection selects every pending candidate for the same `user_id`/`memory_key`, marks siblings `invalidated`, and quarantines all of them. |
| Local mock carries fuzzy preferences | `internal/mock` ships deterministic fuzzy fixtures and can load another local JSON fixture. Ingested items are marked `ambiguous` and require review. |
| Rejected candidates all enter quarantine and require source/diff verification | Every related candidate receives a quarantine record with provenance and a computed `diff_scope`; `VerifyQuarantine` requires both `source_verified` and `diff_verified`. |

## Layout

- `internal/domain` - persisted models, sensitivity/queue rules, review and quarantine projections.
- `internal/mock` - deterministic local fuzzy preference provider plus optional JSON loading.
- `internal/store` - atomic JSON persistence for `state.json` and `archive.json`.
- `internal/service` - review transactions, version fencing, rejection fan-out, quarantine checks, archive records.
- `internal/httpapi` - Go 1.24 method routing and versioned JSON envelopes.
- `cmd/server` - runnable HTTP entry point with graceful shutdown.
- `testdata/mock/fuzzy_preferences.json` - optional local mock fixture.

## Run

```sh
go test ./...
go test -race ./...
go vet ./...
go run ./cmd/server -addr 127.0.0.1:8080 -data ./data
```

Use the bundled fixture instead of the built-in mock:

```sh
go run ./cmd/server \
  -addr 127.0.0.1:8080 \
  -data ./data \
  -mock-file ./testdata/mock/fuzzy_preferences.json
```

The server creates `data/state.json` and `data/archive.json`. Both are written
through same-directory temporary files and atomic renames. The archive file is
a JSON array of append-only records.

## Review Flow

1. Submit a candidate with `user_id`, `memory_key`, `content`, `source`, and
   `purpose`. Optional `sensitivity` is one of `low`, `medium`, or `high`;
   `sensitivity_level` is accepted as an alias. Missing sensitivity is inferred
   conservatively, with health, financial, identity, political, religious,
   sexual, and similar signals routed to the high queue.
2. Inspect `GET /api/v1/reviews?queue=high&status=pending`. Every item includes
   `source`, `purpose`, `sensitivity`, `queue`, `ambiguous`, and `base_version`.
3. Approve or reject with a reviewer id and review comment. Approval also
   accepts an optional `expires_at` validity period.
4. Approval writes one active memory version, archives the replaced version when
   applicable, invalidates same-or-older-base siblings, and records an audit
   event.
5. Rejection leaves active memory untouched, invalidates every pending related
   candidate, quarantines all of them, and records review evidence.
6. Complete quarantine verification with both source and difference checks.

Concurrency is serialized within one service process. The approval transaction
checks the candidate's `base_version` against the current active version while
holding the lock. If another reviewer has already advanced the slot, the
candidate becomes `invalidated` and the request returns HTTP `409`; it never
creates a second valid version for the same base.

## HTTP API

Both `/api/v1` and `/v1` prefixes are accepted.

| Method | Path | Purpose |
| --- | --- | --- |
| `GET` | `/healthz` | Health and data-file locations |
| `POST` | `/api/v1/candidates` | Submit a review candidate |
| `GET` | `/api/v1/reviews` | List review items (`queue`, `status` filters) |
| `GET` | `/api/v1/reviews/{id}` | Read one review item |
| `POST` | `/api/v1/reviews/{id}/decision` | Approve or reject with a `decision` field |
| `POST` | `/api/v1/reviews/{id}/approve` | Approve shortcut |
| `POST` | `/api/v1/reviews/{id}/reject` | Reject shortcut |
| `GET` | `/api/v1/review-records` | Persisted human decisions |
| `GET` | `/api/v1/memories` | Active long-term preferences |
| `GET` | `/api/v1/memories/{user}/{key}` | One active preference slot |
| `GET` | `/api/v1/quarantine` | Quarantine list (`status` filter) |
| `GET` | `/api/v1/quarantine/{id}` | Quarantine detail |
| `POST` | `/api/v1/quarantine/{id}/verify` | Record source and diff checks |
| `GET` | `/api/v1/archive` | Archive records |
| `GET` | `/api/v1/events` | Append-only audit events |
| `GET` | `/api/v1/mock/preferences` | Local fuzzy mock entries |
| `POST` | `/api/v1/mock/ingest` | Ingest the next mock entry |

Submit a preference:

```json
{
  "user_id": "user-1",
  "memory_key": "health_allergy",
  "content": "可能对花生过敏，严重程度尚不确定。",
  "source": {
    "kind": "chat",
    "ref": "message-42",
    "excerpt": "吃了含花生的东西不太舒服"
  },
  "purpose": "在饮食建议中避免潜在过敏风险",
  "sensitivity": "high",
  "ambiguous": true,
  "proposed_expires_at": "2027-01-01T00:00:00Z"
}
```

Approve it:

```json
{
  "reviewer_id": "reviewer-a",
  "comment": "来源已确认，使用期限至 2027-01-01",
  "expires_at": "2027-01-01T00:00:00Z"
}
```

Reject it and request quarantine verification:

```json
{
  "reviewer_id": "reviewer-b",
  "comment": "过敏信息不够可靠，需要核对来源与差异"
}
```

```json
{
  "reviewer_id": "verifier",
  "source_verified": true,
  "diff_verified": true,
  "note": "来源可追溯，差异仅涉及过敏严重程度"
}
```

Successful responses use one envelope:

```json
{
  "service_version": "1.0.0",
  "go_version": "go1.24.x",
  "schema_version": 1,
  "status": "queued",
  "detail": "candidate requires human review",
  "data": {
    "id": "cand-000001",
    "source": {"kind": "chat", "ref": "message-42"},
    "purpose": "在饮食建议中避免潜在过敏风险",
    "sensitivity": "high",
    "queue": "high_sensitivity",
    "status": "pending_review"
  }
}
```

## Archive and Quarantine

Every approval and rejection appends a `review_decision` record. Replacing an
active memory version also appends a `memory_version` record before the new
version is written. The same retained values are emitted under both
`previous_*` and `preserved_*` keys for compatibility:

```json
{
  "id": "arc-000010",
  "record_type": "memory_version",
  "candidate_id": "cand-000003",
  "user_id": "user-1",
  "memory_key": "health_allergy",
  "version": 1,
  "reason": "superseded_by_review_approval",
  "review_comment": "旧审核意见",
  "expires_at": "2026-12-01T00:00:00Z",
  "previous_review_comment": "旧审核意见",
  "previous_expires_at": "2026-12-01T00:00:00Z",
  "memory": {
    "version": 1,
    "content": "旧偏好内容",
    "review": {
      "comment": "旧审核意见",
      "expires_at": "2026-12-01T00:00:00Z"
    }
  }
}
```

Quarantine records keep the rejected candidate's `content`, `source`, `purpose`,
and `diff_scope`. `diff_scope` includes the baseline version and content,
changed field names, and rune offsets (`change_start` inclusive,
`change_end` exclusive) when content changed. A quarantine becomes `verified`
only after both `source_verified` and `diff_verified` are true. Partial checks
are persisted so a second reviewer can complete the remaining check.

## Generated Files

- `state.json` - candidates, active memories, review records, quarantines, events, and mock cursor.
- `archive.json` - append-only `memory_version` and `review_decision` records.

Missing files start from a valid empty state. Corrupt JSON or an unsupported
schema fails startup rather than silently resetting review history.
