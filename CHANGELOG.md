# Changelog

All notable changes to Nordveil are documented in this file.
Format follows Keep a Changelog.

## [Unreleased]

### Added
- Administration **Docs** section with three tabs: **Documentation** (embedded README and guides), **Version history** (parsed from `CHANGELOG.md`), and **System information** (Core/UI/Agent builds, live Postgres and ClickHouse metadata/storage, object counts, and searchable third-party package licences).
- `GET /version` on the ingest agent (`nordveil-agent`) and admin-only `GET /api/docs`, `GET /api/docs/{name}`, `GET /api/changelog`, and `GET /api/system` routes on core.
- Full documentation guides for configuration export/import, HysHys rules and anonymization verification, sizing (1M–100M records), and real-world use cases with 5 before/after anonymization examples.

### Changed
- Docs page uses more width: wider document list (titles wrap instead of being cut), wider article text, and a centred Version history column.
- Go build image pinned to `golang:1.27.5-alpine` and runtime image moved to `alpine:3.24`.
- Updated Go modules (`golang.org/x/crypto` 0.62.0, `golang.org/x/text` 0.45.0, `jackc/puddle/v2` 2.2.4) and UI packages (React 19.3.1, Vite 8.4.5, `@vitejs/plugin-react` 6.4.0).

### Security
- Fixed 4 Go standard library vulnerabilities reachable from Nordveil (including GO-2026-7049 in `net/http` and GO-2026-7038 in `encoding/json`) by building with Go 1.27.5; `govulncheck` and `npm audit` now report none.
- JSON API responses now also send `X-Content-Type-Options: nosniff`.

### Planned
- **PostgreSQL 17 → 18:** major upgrade; needs a dump-and-restore migration of the metadata database. 17 stays supported until then.
- **ClickHouse 26.3 LTS → 26.8 LTS:** move to the next long-term support release after a tested upgrade of the records volume.
- **TypeScript 5.9 → 7.x:** major compiler upgrade for the UI; may need code changes.
- **Sign-in rate limiting per IP address:** today attempts are limited per username (5 per minute) and slowed by bcrypt.
- **Landing page lockfile:** add `package-lock.json` so its deploy tooling can be audited with `npm audit`.
- **Local Go toolchain:** update the Windows development machine from Go 1.27.4 to 1.27.5 (Docker builds already use 1.27.5).
- **Agent `/version` authentication:** the ingest agent's `GET /version` needs no login today; it is only reachable from the local host, but should require a token if exposed.

## [0.5.0] - 2026-12-22

### Added
- Separate **User (reporting)** and **Administration** workspace modes; every role lands on **Dashboards** first, with a top-right profile dropdown to switch modes (admins), view profile, change password, or sign out.
- Compact collapsible user-side sidebar with a flat **Dashboards** list and collapsible groups for **Reports** (custom **Menu group** with `+ Create new group…`), **Anonymization** (by API), and **Data quality** (by API).
- User display names (`users.name`) and self-service `POST /api/auth/profile` so the top-right pill displays a real name instead of the login username.
- In-place **Date range** (including overriding fixed ranges), **Grouping**, and **Refresh** controls inside saved report views, plus **Used in** dashboard jump links.
- Full-width 12-column dashboards with KPI period-over-period deltas, **Donut** charts, gradient area fills on **Line** charts, per-tile time grouping, CSV export, and a safe live **Incoming records** `<TAG_N>` feed tile.
- Read-only access for `viewer` and `reporter` roles to saved anonymization and data quality results (counts and charts only; raw record inspection remains admin-only).
- Starter three-API demo setup (`docs/DEMO.md`, `docs/demo-config.json`) and public GitHub release at `https://github.com/Jaquatech/nordveil`.

### Changed
- Made **Data quality** and **Anonymization** pages full width and wrapped long template field lists to eliminate horizontal scrollbars.

## [0.4.0] - 2026-12-08

### Added
- Rule-based **Data quality** check engine (`/api/dq/*`) supporting required, type, min/max, min/max length, RE2 pattern, allowed values, unique, notFuture, and notBefore rules.
- Automatic rule suggestions (`POST /api/dq/suggest`) proposing starter rules and allowed values from reportable fields.
- Data quality templates, saved run results (counts only), side-by-side run comparison, and admin-only raw failed record inspection.
- Configuration export and import (`GET /api/config/export`, `POST /api/config/import`) for APIs, reports, dashboards, and templates without users, tokens, or records.

## [0.3.0] - 2026-12-07

### Added
- **Anonymization** verification check engine (`/api/anon/*`) classifying field values as anonymized, partly anonymized, not anonymized, or missing.
- Embedded **HysHys 0.6.0** rule catalogue (`GET /api/anon/labels`, 29 tag types) with expected tag checks, `wrongLabel` tracking, and checksum-backed leak detection.
- Templates, saved results, time-bucketed stacked charts, and side-by-side result comparisons.

## [0.2.0] - 2026-12-06

### Added
- Parameterized ClickHouse report builder (`POST /api/reports/query`) with `count`, `sum`, `avg`, `min`, `max`, field/time grouping, filters, exact per-value decimal rounding, and CSV export.
- Relative (`last N`), fixed, and follow-dashboard date ranges, plus dashboard-wide date range override.
- Saved reports and live dashboards with configurable refresh intervals (off, 5 s, 30 s, 1 min, 5 min).
- Role-based access control (`admin`, `reporter`, `viewer`), user management, session cookies, and password changes.

## [0.1.0] - 2026-12-05

### Added
- Stateless Go ingest gateway (`POST /v1/ingest/{slug}`) accepting single JSON objects or batches up to 10,000 records (10 MB).
- Versioned API definitions, schema releases polled by the agent every 5 seconds, and SHA-256 hashed `nv_` client tokens.
- ClickHouse `MergeTree` storage partitioned monthly with `ZSTD(3)` compression and automatic `tagged_fields` placeholder detection.
- Initial React + TypeScript + Vite management UI and Docker Compose deployment stack.
