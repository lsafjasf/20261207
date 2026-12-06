# 20261207

Repository initialized for 20261207.

## Dataset Review Service

Go 1.24 standard-library HTTP service for continuously re-checking image
dataset annotation quality and coverage. No third-party dependencies; state
is JSON files under `data/mock/`, persisted with atomic temp-file renames.

### Domain rules

- **Coverage gaps** are counted by category, source and annotation version
  against `data/mock/coverage_targets.json`. Quarantined images are not
  reviewable and never count toward coverage.
- **Reviewable disputes** only lists samples in the `disputed` state.
- **Human arbitration** is the only way to close a dispute (`uphold`,
  `correct`, `quarantine`). The arbitrator identity is retained permanently on
  the sample and in its history.
- **Model candidates are advisory.** A model label is applied only when a
  human submits `useModelCandidate: true`; otherwise an explicit
  `resolvedLabel` is required.
- **Sensitive marks** are stored as flags with reasons and an audit event;
  flagged samples stay in the dataset and in training exports with the flag.
- **Duplicate clustering** groups images by `contentHash` but never merges
  records. Each image keeps its own license; a cluster whose members carry
  different licenses reports `licenseConflict: true`.
- **Bounding boxes are local mocks** read from `data/mock/mock_bboxes.json`;
  there is no live model call.
- **Quarantine excludes from training.** Disputed images moved to the
  quarantine set never appear in `GET /api/v1/training/export`, while the
  arbitrator and reason remain visible via `GET /api/v1/quarantine`.

### Run and test

```sh
go run ./cmd/server            # serves on :8080 (ADDR / DATA_DIR overridable)
go test ./...                  # unit and httptest coverage
go vet ./...
```

### HTTP API

| Method | Path | Purpose |
| --- | --- | --- |
| GET | `/healthz` | Liveness probe |
| GET | `/api/v1/gaps` | Coverage gap report per category/source/version |
| GET | `/api/v1/disputes` | Reviewable (still disputed) images |
| GET | `/api/v1/samples` | List samples, filters: `category`, `source`, `status` |
| GET | `/api/v1/samples/{id}` | One sample with arbitration and flags |
| POST | `/api/v1/samples/{id}/arbitrate` | Human decision: `uphold` / `correct` / `quarantine` |
| POST | `/api/v1/samples/{id}/sensitive` | Add sensitive flag and reasons |
| POST | `/api/v1/samples/{id}/recategorize` | Change category with audit event |
| GET | `/api/v1/samples/{id}/history` | Per-sample audit trail |
| GET | `/api/v1/samples/{id}/bboxes` | Locally mocked bounding boxes |
| GET | `/api/v1/duplicates` | Duplicate clusters and license conflicts |
| POST | `/api/v1/duplicates/recluster` | Recompute and persist cluster assignments |
| GET | `/api/v1/training/export` | Training rows; quarantined images excluded |
| GET | `/api/v1/quarantine` | Quarantine set with retained arbitrator |

### Layout

- `cmd/server` — process entrypoint, boot-time clustering.
- `internal/domain` — core types and lifecycle constants.
- `internal/store` — JSON persistence and in-memory index.
- `internal/duplicates` — content-hash clustering with license-diff flags.
- `internal/mockbbox` — local mock bounding-box provider.
- `internal/review` — gap statistics, arbitration, flags, history, export rules.
- `internal/httpapi` — stdlib `http.ServeMux` routes and JSON handlers.
