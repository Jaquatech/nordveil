# Nordveil: code map and rules

Data gateway: define an API, release it, ingest records, report on them. Dev on Windows with Docker; production on Rocky Linux.

## Map
| Path | What |
|---|---|
| `agent/` | Ingest gateway. `gateway.go`: `POST /v1/ingest/{slug}`, `GET /healthz` (`{"status":"ok","apis":N}`); `main.go`: release polling, storage |
| `core/` | Management API (`server.go`). `apis.go`: create, list, edit, delete APIs; client tokens (list, revoke). `auth.go`: sign-in, sessions, admin guard, first admin; `auth_postgres.go`: user and session storage. `ui.go`: serves the built UI at `/` from `UI_DIR` (default `/ui`). `report_query.go`: report definition checks and the pure SQL builder (`buildReport`), result formatting. `reports.go`: `POST /api/reports/query` (runs three ClickHouse queries), saved reports CRUD. `dashboards.go`: dashboards CRUD (definition check, tiles must name existing reports). `schema.sql` = Postgres tables, `records.sql` = ClickHouse table |
| `ui/` | Admin UI (React + TypeScript, Vite). `src/main.tsx`: app root (session, hash routes `#/dashboards` (default), `#/dashboards/new`, `#/dashboards/{id}`, `#/dashboards/{id}/edit`, `#/apis`, `#/apis/new`, `#/apis/{slug}`, `#/apis/{slug}/edit`, `#/reports`, `#/reports/new`, `#/reports/{id}`); `src/api.ts`: JSON client, report and dashboard types; `Login`, `Shell`, `ApisPage`, `ApiBuilder` (create and edit), `ApiDetail` (tokens, delete), `Records`. Report maker: `ReportsPage` (list), `ReportEditor` (state, save, delete) with `ReportControls` and `ReportPreview`; `ReportOutput.tsx` (headline, notes, chart, group and sample tables, shared by the maker and dashboard tiles); `reportModel.ts` (form to definition, operators by type, datetime conversion); `useReportRun.ts` (debounced, abortable runs; optional interval that pauses while the page is hidden); `chartData.ts` (pure: time fill, scales, bar paths); `ChartBars` and `ChartTime` (own SVG); `ChartParts` (tooltip, width). Dashboards: `DashboardsPage` (list), `DashboardEditor` (name, refresh, tiles), `DashboardView` (time window, grid), `DashboardTile` (runs one saved report on the dashboard's schedule); `dashboardModel.ts` (pure: refresh options, window start, tile limit). `format.ts`: number and date display. Design system: `src/styles.css`. Built by `npm --prefix ui run build` and copied into the core image at `/ui` |
| `internal/schema` | Field types, schema checks, record validation |
| `internal/tags` | Anonymization placeholder detection (`<EMAIL_1>`) |
| `internal/release` | What core publishes to the agent; token hashing |
| `internal/clickhouse` | Minimal HTTP client |
| `internal/web` | JSON replies, bearer auth, server, health probe |
| `deploy/docker-compose.yml` | postgres, clickhouse, core (127.0.0.1:6100), agent (127.0.0.1:6101) |
| `scripts/` | `dev-init.ps1` (local secrets), `smoke.ps1` (end-to-end check) |

## Behaviour
- core serves the built UI at `GET /` from `UI_DIR`. An existing file is served; any other GET outside `/api/` and `/internal/` gets `index.html`. Unknown `/api/...` is a JSON 404. Responses carry a CSP and `nosniff`. `/assets/` is cached immutably; `index.html` is `no-cache`. A missing directory makes `/` a 404.
- Only required fields are validated (present, right type; a placeholder is accepted). Extra fields are stored.
- Type `decimal` takes the same values as `number`, with `decimals` 0 to 6 (default 2; other types reject `decimals`). Extra decimals are never a reason to reject, and the stored value is kept exactly as sent. Rounding to `decimals` happens where values are shown (UI incoming records, `title` keeps the original) and must happen per value before summing in reports.
- A batch is stored whole or not at all. Limits: 10 MB, 10000 records.
- Client tokens: `Authorization: Bearer nv_...` or `X-Api-Token`. Only SHA-256 hashes are stored.
- The agent reads releases from core every 5 s and keeps the last known set if core is down.
- Admin endpoints (`/api/apis`) accept the `ADMIN_TOKEN` bearer or a session cookie `nv_session` from `POST /api/auth/login` (12 h, only its SHA-256 hash stored). Cookie requests other than GET/HEAD, and login and logout, need `X-Nordveil: 1` (else 403). No CORS headers. `/internal/releases` takes only `INTERNAL_TOKEN`. There are no user roles yet.
- Core creates the first user from `ADMIN_USER` and `ADMIN_PASSWORD` (password ≥ 12 characters) only while `users` is empty. `COOKIE_SECURE=true` sets the Secure cookie flag.
- Fields with placeholders are listed per record in `tagged_fields`; reporting must leave them out.
- Admin API for APIs (same admin guard as `POST /api/apis`): `PUT /api/apis/{slug}` changes `name` and `fields` only; the slug cannot change (400), and the released schema stays until the next release. `GET /api/apis` adds `releasedFields` (null for a draft) and `unreleasedChanges`. `DELETE /api/apis/{slug}` deletes the API's records in ClickHouse first, then the row and its tokens; if ClickHouse fails, nothing else changes (500). Creating an API also deletes leftover records with its slug. `GET /api/apis/{slug}/tokens` lists labels and creation times, never tokens or hashes. `DELETE /api/apis/{slug}/tokens/{id}` revokes one token (404 for a bad id or another API's token).
- Reports (admin guard): `POST /api/reports/query` aggregates a released API (count, sum, avg, min, max; grouped; filtered; time range). Usable fields are the released `reportable` fields plus `$received`. A value or field name reaches ClickHouse only as a `{pN:String}` parameter. Records with a tagged field in use are left out (`excludedTagged`). A matching record with a missing measure or group date is left out and counted in `skipped`. Each decimal value is rounded per value before aggregation; `total` is the true aggregate, not an average of groups. Groups are capped at 500 rows. Saved reports: `GET/POST /api/reports`, `PUT/DELETE /api/reports/{id}`, with the same definition check. A saved report is checked when it is saved; each run checks it again against the schema released at that time, so a report can start failing (400) after a release changes a field.
- Dashboards (admin guard, same status codes as reports): `GET/POST /api/dashboards`, `GET/PUT/DELETE /api/dashboards/{id}`. Definition `{"refreshSeconds":0|5|30|60|300,"tiles":[{"reportId","width":"half|full"}]}`, at most 24 tiles; every `reportId` must exist when saved (400 otherwise). A tile keeps its `reportId` after the report is deleted, and the UI says so. Deleting a dashboard never deletes reports. Dashboards run no query on the server: each tile posts its saved report to `POST /api/reports/query`.

## Rules
- Never log or return record values, tokens or passwords. Error messages name fields, not values.
- Values go to SQL only as parameters (`$1` in Postgres, `{name:Type}` in ClickHouse).
- Standard library first. New dependencies need the task to say so.
- Checks: `gofmt -l .` is empty, `go vet ./...`, `go test ./...`.
