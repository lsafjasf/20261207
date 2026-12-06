# 20261207

Repository initialized for 20261207.

## Cross-Modal Licensing Service

Go 1.24, standard library only (`net/http`, `encoding/json`). Maintains an
authorization matrix for image, audio and document assets, and manages
license changes through staged approval.

### Workflow

1. `POST /assets/{id}/license-changes` — request a license change; the
   response **first lists all affected derived content** (`impact_listed`).
2. `POST /license-changes/{id}/review` — enter per-item review.
3. `POST /license-changes/{id}/items/{derivedId}/replacement` — file a
   per-item replacement application; `.../approve` approves one item.
4. `POST /license-changes/{id}/approve` — completes approval only when every
   item is approved (region conflicts must be resolved first).
5. `POST /license-changes/{id}/finalize` — applies the new license and
   generates new versions. **No new version is generated before re-approval.**

### Guarantees

- Authorization basis and audit records retain old values (old license, old
  purpose) and are appended to a JSON file (`AUDIT_FILE`, default
  `data/audit.json`).
- Historical exports (`POST /derived/{id}/export`, `GET /exports`) keep the
  original purpose identifier forever.
- A local mock (`internal/licensing/mock.go`) reports region restriction
  conflicts while the derived content keeps its resource lease, processing
  status and permissions.

### Run

```sh
ADDR=:8080 AUDIT_FILE=data/audit.json go run ./cmd/server
go test ./...
```
