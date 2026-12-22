# Nordveil sizing and tuning guide

Nordveil runs as four containers: stateless Go `agent`, Go `core` (management & UI), PostgreSQL 17 (metadata only), and ClickHouse 26.3 (records and analytics).

## Hardware recommendations (1M–100M records)

| Scale | CPU | RAM | NVMe Disk | Typical disk used | Refresh cadence |
|---|---|---|---|---|---|
| **1M records** | 2 vCPU | 4 GB | 20–30 GB | ~0.5–1.5 GB | 5–30 s |
| **10M records** | 4 vCPU | 8–16 GB | 80–120 GB | ~3–10 GB | 10–60 s |
| **100M records** | 8–16 vCPU | 32–64 GB | 300–500 GB | ~25–80 GB | 30 s–5 min |

Estimates assume ~1–2 KB uncompressed JSON per record (typically 5×–10× smaller on disk because `records.raw` uses `CODEC(ZSTD(3))`).

## Storage layout

- **ClickHouse (`records`):** `MergeTree` engine partitioned by `toYYYYMM(received_at)` and ordered by `(api_slug, received_at)`. Bounded date ranges on reports and dashboards prune partitions automatically so queries scan only relevant months.
- **PostgreSQL:** Holds only API schemas, users, roles, sessions, hashed client tokens, saved reports, dashboards, templates, and saved check count summaries. Even at 100M ingested records, Postgres typically stays well under 1 GB.

## Ingest and dashboard tuning tips

- **Batch writes:** `POST /v1/ingest/{slug}` accepts arrays up to 10,000 records (10 MB). Batching 100–2,000 records per request drastically lowers HTTP and ClickHouse merge overhead at 10M–100M scale.
- **Bounded ranges:** Prefer relative ranges (`Last 7 days`, `Last 30 days`, `Last 90 days`) on high-volume dashboards rather than `All time`.
- **Refresh intervals:** Use `5 s` or `30 s` for active wallboards and pilot streams; use `1 min` or `5 min` for multi-million-row historical dashboards with many concurrent viewers.
