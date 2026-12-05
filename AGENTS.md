# Nordveil: code map and rules

Data gateway: define an API, release it, ingest records, report on them. Dev on Windows with Docker; production on Rocky Linux.

## Map
| Path | What |
|---|---|
| `agent/` | Ingest gateway. `gateway.go`: `POST /v1/ingest/{slug}`, `GET /healthz` (`{"status":"ok","apis":N}`); `main.go`: release polling, storage |
| `core/` | Management API (`server.go`). `schema.sql` = Postgres tables, `records.sql` = ClickHouse table |
| `internal/schema` | Field types, schema checks, record validation |
| `internal/tags` | Anonymization placeholder detection (`<EMAIL_1>`) |
| `internal/release` | What core publishes to the agent; token hashing |
| `internal/clickhouse` | Minimal HTTP client |
| `internal/web` | JSON replies, bearer auth, server, health probe |
| `deploy/docker-compose.yml` | postgres, clickhouse, core (127.0.0.1:6100), agent (127.0.0.1:6101) |
| `scripts/` | `dev-init.ps1` (local secrets), `smoke.ps1` (end-to-end check) |

UI (React + TypeScript) is not started.

## Behaviour
- Only required fields are validated (present, right type; a placeholder is accepted). Extra fields are stored.
- A batch is stored whole or not at all. Limits: 10 MB, 10000 records.
- Client tokens: `Authorization: Bearer nv_...` or `X-Api-Token`. Only SHA-256 hashes are stored.
- The agent reads releases from core every 5 s and keeps the last known set if core is down.
- Admin endpoints use one `ADMIN_TOKEN` until user roles exist.
- Fields with placeholders are listed per record in `tagged_fields`; reporting must leave them out.

## Rules
- Never log or return record values, tokens or passwords. Error messages name fields, not values.
- Values go to SQL only as parameters (`$1` in Postgres, `{name:Type}` in ClickHouse).
- Standard library first. New dependencies need the task to say so.
- Checks: `gofmt -l .` is empty, `go vet ./...`, `go test ./...`.
