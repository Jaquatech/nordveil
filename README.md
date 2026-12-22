# Nordveil

Data gateway and analytics platform: create APIs, ingest data, report on it in near real time.

![Nordveil overview: define an API, send data, analyse and verify it](docs/nordveil-overview.png)

## Run locally (Docker Desktop)

### Windows (PowerShell)

```powershell
powershell -ExecutionPolicy Bypass -File scripts\dev-init.ps1     # once: creates deploy\.env
docker compose -f deploy\docker-compose.yml up -d --build
powershell -ExecutionPolicy Bypass -File scripts\smoke.ps1
```

### macOS / Linux (bash)

```bash
[ -f deploy/.env ] || {
  for k in POSTGRES_PASSWORD CLICKHOUSE_PASSWORD ADMIN_TOKEN INTERNAL_TOKEN ADMIN_PASSWORD; do
    echo "$k=$(openssl rand -hex 24)"
  done
  echo "ADMIN_USER=admin"
} > deploy/.env
docker compose -f deploy/docker-compose.yml up -d --build
```

| Service | Address |
|---|---|
| core (management & UI) | http://127.0.0.1:6100 |
| agent (ingest) | http://127.0.0.1:6101 |
| postgres | 127.0.0.1:6102 |
| clickhouse | 127.0.0.1:6103 |

Stop with `docker compose -f deploy/docker-compose.yml down` (data stays in volumes).

## Demo with HysHys (anonymized ingest)

[HysHys](https://github.com/Jaquatech/hyshys) is the companion privacy proxy. When placed in front of Nordveil, HysHys Relay (`:6112`) masks personal data in incoming JSON records before forwarding them to the Nordveil agent (`:6101`).

![Data is masked first, then stored and analysed](docs/hyshys-demo-flow.png)

Quick connection (with both apps running in Docker on the same computer):
1. Clone [HysHys](https://github.com/Jaquatech/hyshys) next to `nordveil` and start it with `docker compose up -d --build`.
2. Open HysHys at http://localhost:6110, create its admin user, and add a relay route pointing to `http://host.docker.internal:6101/v1/ingest/<api-slug>`.
3. Open Nordveil at http://localhost:6100, create and release the API, and create a client token.
4. Send JSON records to `http://localhost:6112/r/<route-id>` with `Authorization: Bearer <nordveil-client-token>`.

For the full Windows and macOS setup, HysHys rule configuration, three sample APIs (Sales, Tickets, Mobile connections), and a step-by-step demo walkthrough, see **[docs/DEMO.md](docs/DEMO.md)**. You can import **[docs/demo-config.json](docs/demo-config.json)** under **Settings > Import configuration** to load the three demo APIs and starter check templates automatically.

## Use the UI

Everyone (`admin`, `reporter`, and `viewer`) lands on the **reporting side** first after signing in. The compact left sidebar lists **Dashboards** (flat list), **Reports** (collapsible groups defaulting to API name, or custom **Menu group**), **Anonymization** (grouped by API), and **Data quality** (grouped by API):

- **Dashboards** are listed directly under **Dashboards** with no API sub-grouping.
- **Reports** default to their API's display name. Builders can pick an existing **Menu group** or choose **+ Create new group…** in the report editor. Opening a saved report includes in-place **Date range** (even modifying saved fixed ranges for the visit), **Grouping**, and **Refresh** controls plus **Used in** dashboard jump buttons at the top.
- **Anonymization** and **Data quality** list saved check reports grouped by **API**, showing aggregate counts and charts only (raw failed message inspection stays strictly on the Admin side).

Use the **profile dropdown** in the top-right corner (showing your display **Name** when set) for **Profile** (edit display name), **Change password**, **Sign out**, and (for administrators) switching between **Administration** (APIs, tokens, check runners/templates, raw record inspection, Users, Settings) and **Reporting**.

On the **Reports** page, **New report** builds a report on a released API: choose what to show (count, or sum, average, minimum or maximum of a number field), group it by a field or by time (day, week, month or year), filter it, limit it to a date range, and pick a chart. The preview updates as you change it, and can also refresh every 5 seconds to 5 minutes. Save it to come back to it later. **Export CSV** downloads the result on screen as a semicolon-separated file.

A report's date range has three modes. **Fixed dates** uses a from and/or to time. **Last N** counts back from each run: N minutes, hours, days, weeks or months (up to 10000). **Follow the dashboard** uses the range of the dashboard the report sits on; on its own, the report, its preview and its CSV show all time.

On the **Dashboards** page, **New dashboard** puts saved reports and an optional live **Incoming records** feed side by side in a full-width 12-column grid. The **Incoming records** tile shows the API name, a short summary of reportable non-tagged fields (omitted for viewers), and green `<TAG_N>` anonymization placeholder chips — raw unmasked personal data is never shown. Add a report, pick its width (quarter, third, half, two thirds or full), choose an accent colour for KPI number tiles, add an optional subtitle, and set how often the tiles update (off, 5 s, 30 s, 1 min or 5 min). When a dashboard has a bounded date range, KPI cards also show the change against the previous period. Time-grouped chart tiles let you switch between daily, weekly, monthly and yearly in place, and every chart/table tile has a one-click **CSV** export. The date range picker offers all time, quick presets (last hour, 24 hours, 7, 30 or 90 days), any "last N" or two dates. Reports that follow the dashboard use its range. **Apply to all reports** applies it to every report on the dashboard, and then a tile's own range is replaced. Viewers can change the range and refresh interval for their visit (or click **Refresh now**); the saved defaults are edited by a reporter or an administrator. Reports support **Bar**, **Line** (with area fill), **Donut**, **Table** and **Number** charts.

Open http://localhost:6100 and sign in with `ADMIN_USER` and `ADMIN_PASSWORD` from `deploy\.env`. Create an API, release it, create a client token, and watch records arrive.

On an API's page you can also:
- **Edit** its name and fields. Changes take effect after you release the API; records already received are not changed.
- **Data quality** opens a new data quality check for this API (see below). Only admins see it.
- **Revoke** a client token. It stops working within 5 seconds.
- **Delete** the API. This removes it, its client tokens and all its records permanently.

## Anonymization check

Admins open **Anonymization** to see how well personal fields are anonymized. **New check** picks a released API, some of its fields (up to 20), a date range and a time grouping. **Run check** counts the messages whose chosen fields hold only placeholder tags such as `<EMAIL_1>` (Anonymized), a tag plus other text (Partly anonymized), no tag (Not anonymized), or nothing at all (Fields missing). The result shows the totals, a chart over time, the counts per field and, on request, the stored messages of one status. **That list shows stored messages: values that failed anonymization can contain personal data.** **Save as template** keeps the check to run again on a new range or another API. **Save results** keeps the counts only (up to 500), and two saved results can be compared. `scripts\smoke-anon.ps1` checks this end to end against a running stack.

The check knows the tags of the HysHys rule catalogue (HysHys 0.6.0, generated 2026-12-06). Each chosen field has **Expected tag types**: Any (the default), or the types the field should hold, for example `EMAIL`. A value of only tags counts as Anonymized only when every tag has an expected type; otherwise it counts as Partly anonymized and in **Unexpected tag type**. **Tags and rules** lists, per field, the tag types found, the rules behind them and a plain explanation (**What is this?**); a tag outside the catalogue is flagged. **Possible leaks** lists, per field, which kinds of personal data (personal ID, email, phone, IBAN, card, IPv4, keys and secrets, Finnish business ID) the values that were not anonymized look like. That is a pattern match only: the message list shows whether a checksum or structure check also passed, and explains the rule in words. Names and organisations are not detected. **HysHys rules** (from the Anonymization page) lists every tag type with its rules, checks and patterns.

## Data quality check

Admins open **Data quality** to check the stored records of a released API against rules per field, over a date range (also through `/api/dq/*`). **New check** picks an API and suggests rules: the fields that got rules are ticked, each with a folded **Rules** block that shows only the rules that fit the field's type. **Suggest again** starts over from the suggestions. The result shows a chart over time, the totals, **Problems found** (each failed check per field, in words), the counts per field and, on request, the stored messages of one status. **That list shows stored values.** Templates, saved results (with compare, run again and delete) work as in the anonymization check. The rules: required, type, minimum and maximum, text length, pattern, allowed values, unique, not in the future, not before a date. A run counts records and fields as OK, Invalid or Missing (values that are only anonymization tags are Skipped), per time bucket and per failed rule. `/api/dq/records` lists the stored records of one status: **that shows stored values.** `/api/dq/suggest` proposes starting rules, and for reportable text fields with few values it proposes those values as allowed. Templates and saved results (counts only) work like the anonymization ones. `scripts\smoke-dq.ps1` checks this end to end against a running stack.

## Users and roles

An administrator adds people on the **Users** page, with one of three roles:

- **Admin**: everything, including **Administration** (APIs, client tokens, records, check runners/templates, raw message inspection, users, and settings).
- **Reporter**: builds reports and dashboards, runs ad hoc queries, and views saved anonymization and data quality reports (counts only). Sees only released APIs and their reportable fields.
- **Viewer**: opens dashboards, saved reports, and saved anonymization and data quality reports (counts only), read only. No editor, and no raw sample records.

Changing a role or a password signs that user out everywhere. Nobody can delete their own account, and the last administrator cannot be removed or demoted.

## Sign in to core

The first administrator is created at startup, while the database has no users, from `ADMIN_USER` (`admin`) and `ADMIN_PASSWORD` in `deploy\.env`. The UI above uses the same account. To sign in with curl:

1. Save the body as `login.json`: `{"username":"admin","password":"<ADMIN_PASSWORD from deploy\.env>"}`
2. Run `curl.exe -c nv.txt -H "X-Nordveil: 1" -H "Content-Type: application/json" --data-binary @login.json http://127.0.0.1:6100/api/auth/login`
3. Call admin routes with the saved cookie: `curl.exe -b nv.txt http://127.0.0.1:6100/api/apis`

Delete `login.json` and `nv.txt` when you are done. Sessions last 12 hours. `POST /api/auth/logout` ends one.

- `ADMIN_PASSWORD` is used only when no user exists yet. Changing it later does nothing. To change a password, open the top-right **profile dropdown > Change password**, or an administrator sets it on the **Users** page.
- **Settings > Export / Import configuration** copies APIs, reports, dashboards, and check templates between installations (never users, client tokens, saved results, or received records).
- After editing `deploy\.env`, run `docker compose -f deploy\docker-compose.yml up -d` to apply it.
- Set `COOKIE_SECURE=true` only when core is served over HTTPS.

Demo setup with HysHys: [docs/DEMO.md](docs/DEMO.md). Code map and rules: [AGENTS.md](AGENTS.md).
