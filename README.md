# Tenant-Scoped Release Notes

A Go 1.24 standard-library HTTP service for generating release notes that only
include changes visible to a tenant. Diff entries come from an in-process mock
catalog; tenant profiles, previews, sent snapshots, and retractions are retained
in a JSON state file.

## Run

```bash
go run ./cmd/notesd -addr 127.0.0.1:8080 -state data/state.json
```

The mock catalog contains three tenants with different versions, feature flags,
and permissions:

| Tenant | Version | Features | Permissions |
| --- | --- | --- | --- |
| `acme` | `1.7.0` | `beta_reports`, `sso` | `admin:sso`, `releases:read`, `reports:read` |
| `globex` | `1.4.0` | `sso` | `releases:read`, `reports:read` |
| `initech` | `2.0.0` | `sso` | `billing:read`, `releases:read` |

## Visibility Rules

For each local mock diff entry, the visible scope is the intersection of:

- **Version:** the entry version must be at or below the tenant version, and an
  optional maximum version must still include the tenant version.
- **Tenant:** an entry with `tenant_ids` is visible only to those tenants; an
  empty list means all tenants.
- **Features:** every `required_features` flag must be enabled for the tenant.
- **Permissions:** every `required_permissions` entry must be present in the
  effective permission set. The effective set is the intersection of the
  tenant's permissions and the caller's optional permission override.
- **Retractions:** entries previously retracted for this tenant are excluded.

The effective version can be selected in the review request, but it may not be
newer than the tenant's assigned version.

## API

| Method | Path | Purpose |
| --- | --- | --- |
| `GET` | `/healthz` | Health check |
| `GET` | `/api/tenants` | List tenant profiles |
| `GET` | `/api/tenants/{tenantID}` | Read one tenant profile |
| `PATCH` | `/api/tenants/{tenantID}` | Change version, features, or permissions |
| `POST` | `/api/reviews` | Generate a review for a tenant |
| `GET` | `/api/reviews/{reviewID}` | Read the complete review back |
| `GET` | `/api/reviews/{reviewID}/items/{entryID}` | Preview one review item |
| `POST` | `/api/reviews/{reviewID}/send` | Freeze the review into a sent snapshot |
| `GET` | `/api/snapshots/{snapshotID}` | Read a sent snapshot |
| `PUT/PATCH/DELETE` | `/api/snapshots/{snapshotID}` | Rejected with `409 immutable_sent_note` |
| `POST` | `/api/tenants/{tenantID}/retractions` | Record a tenant-local retraction |
| `GET` | `/api/tenants/{tenantID}/retractions` | Read tenant retraction records |
| `GET` | `/api/diagnostics/scopes` | Inspect per-tenant scope cache state |

Generate a review:

```bash
curl -sS -X POST http://127.0.0.1:8080/api/reviews \
  -H 'Content-Type: application/json' \
  -d '{"tenant_id":"acme"}'
```

The response contains `id`, scope metadata, and ordered `items`. Each item has a
full diff entry, rendered preview fields, and a `preview_url`. Read one item
directly using the returned URL:

```bash
curl -sS http://127.0.0.1:8080/api/reviews/$REVIEW_ID/items/diff-0004
```

Optionally restrict the caller's permission scope. An explicit empty array
produces an empty effective permission set:

```json
{"tenant_id":"acme","permissions":["reports:read"]}
```

Send and snapshot the review:

```bash
curl -sS -X POST http://127.0.0.1:8080/api/reviews/$REVIEW_ID/send
```

Sending is one-way. A second send returns `409 already_sent`; modifying or
deleting the resulting snapshot returns `409 immutable_sent_note`.

Retract one item from that tenant's sent snapshot:

```bash
curl -sS -X POST http://127.0.0.1:8080/api/tenants/acme/retractions \
  -H 'Content-Type: application/json' \
  -d '{"snapshot_id":"'$SNAPSHOT_ID'","entry_ids":["diff-0006"],"reason":"delayed"}'
```

The retraction record stores `diff.removed` and `diff.retained`, both with full
entry content. It does not rewrite the sent snapshot. Future reviews for `acme`
exclude the retracted entry, while `globex` and other tenants are unaffected.

Changing a tenant profile or creating a tenant retraction invalidates only that
tenant's scope cache. `GET /api/diagnostics/scopes` shows the cached scope key
and hit/miss counters.

## JSON State

`-state` points to the atomic JSON persistence file. It contains:

- `tenants`: current tenant profiles.
- `reviews`: readback records with ordered preview items.
- `snapshots`: sent release notes with full diff entries, scope, sent time, and
  a SHA-256 digest.
- `retractions`: per-tenant records containing the removed and retained diff.

Writes go to a temporary file in the same directory, are synced, and then
atomically replace the target file. Missing state files start with the local
mock catalog.

## Verify

```bash
go test ./...
go test -race ./...
go vet ./...
```

Tests cover visibility intersection, permission narrowing, item-by-item
readback, immutable sending, retraction isolation, scoped cache invalidation,
JSON round trips, and the HTTP API.
