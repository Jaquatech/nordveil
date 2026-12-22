# Nordveil + HysHys demo setup

End-to-end local Docker demo showing [HysHys](https://github.com/Jaquatech/hyshys) masking personal data before it reaches [Nordveil](https://github.com/Jaquatech/nordveil) for storage, live reporting, anonymization verification, and data quality checks.

All example records in this guide are fictional.

## Overview and data flow

![Data is masked first, then stored and analysed](hyshys-demo-flow.png)

Source systems send JSON records to HysHys Relay (`:6112`), which masks personal data using its active rules and forwards the cleaned payload to the Nordveil ingest agent (`:6101`). HysHys is optional: a source can also send directly to `http://localhost:6101/v1/ingest/<api-slug>` with its Nordveil client token.

![Nordveil overview: define an API, send data, analyse and verify it](nordveil-overview.png)

All ports are bound to `127.0.0.1` (this computer only):

| Service | Port | Purpose |
|---|---|---|
| Nordveil core & Web UI | `6100` | Admin UI, API builder, reports, dashboards, checks |
| Nordveil agent | `6101` | Ingest gateway (`POST /v1/ingest/<api-slug>`) |
| Nordveil Postgres | `6102` | Metadata, APIs, users, reports, dashboards, templates |
| Nordveil ClickHouse | `6103` | Received records and analytics |
| HysHys Admin UI | `6110` | Rules, rule sets, client keys, relay routes, overview |
| HysHys LLM proxy (live) | `6111` | OpenAI / Anthropic compatible proxy (outside this data flow) |
| HysHys Relay | `6112` | JSON relay (`POST /r/<route-id>`) used for Nordveil ingest |
| HysHys Debug | `6113` | Dry-run / inspector listener (outside this data flow) |

## 1. Start Nordveil and HysHys

### Prerequisites
- Docker Desktop (running)
- Git
- While either repository is still private: GitHub access (e.g. `gh auth login`)

### Windows (PowerShell)

Clone both repositories into the same parent folder:

```powershell
git clone https://github.com/Jaquatech/nordveil.git
git clone https://github.com/Jaquatech/hyshys.git
```

Start Nordveil (creates `deploy\.env` once with random local secrets and builds the containers):

```powershell
cd nordveil
powershell -ExecutionPolicy Bypass -File scripts\dev-init.ps1
docker compose -f deploy\docker-compose.yml up -d --build
```

Optional end-to-end check:

```powershell
powershell -ExecutionPolicy Bypass -File scripts\smoke.ps1
```

Start HysHys:

```powershell
cd ..\hyshys
docker compose up -d --build
```

### macOS / Linux (bash)

Clone both repositories into the same parent folder:

```bash
git clone https://github.com/Jaquatech/nordveil.git
git clone https://github.com/Jaquatech/hyshys.git
```

Create Nordveil's `deploy/.env` once (an existing file is kept) and start it:

```bash
cd nordveil
[ -f deploy/.env ] || {
  for k in POSTGRES_PASSWORD CLICKHOUSE_PASSWORD ADMIN_TOKEN INTERNAL_TOKEN ADMIN_PASSWORD; do
    echo "$k=$(openssl rand -hex 24)"
  done
  echo "ADMIN_USER=admin"
} > deploy/.env
docker compose -f deploy/docker-compose.yml up -d --build
```

Start HysHys:

```bash
cd ../hyshys
docker compose up -d --build
```

### First sign-in
- **Nordveil:** open http://localhost:6100 and sign in as `admin` with `ADMIN_PASSWORD` from `deploy/.env`.
- **HysHys:** open http://localhost:6110 and create its first admin user.

### Optional: import the demo configuration (or an existing setup)
- **Nordveil (fastest):** open **Settings > Import configuration** and import **[docs/demo-config.json](demo-config.json)**. It adds all three demo APIs already released (`sales-data-api`, `ticket-data-api`, `mobile-connection-data-api`), 24 starter reports, 3 full-width dashboards (**Sales overview**, **Service desk**, and **Mobile network**, each with 4 KPI cards, area trend chart, donut chart, bar charts, and a live **Incoming records** `<TAG_N>` feed), plus the **Sales data** anonymization template and **Sales data quality** data quality template in one step. Then only create a client token for each API.
- **Between machines:** on the source machine use **Settings > Export configuration**; on the new machine use **Settings > Import configuration**. This adds missing APIs, reports, dashboards, and check templates. Users, client tokens, saved results, and received records are not exported — create new client tokens afterwards.
- **HysHys:** use **Settings** export/import to copy rules, rule sets, and relay routes in the same way.

## 2. Configure HysHys rules

These built-in rules are **on by default** in HysHys: Email, Phone, IPv4, IBAN, Payment card, Personal ID (FI), Business ID (FI), JWT, API key, AWS key, Private key, and secret assignments.

For the three sample APIs below, also turn on:
- **Person name** (`name`)
- **IMEI** (`eu.imei`)
- **IMSI** (`eu.imsi`)

You can either enable them globally on HysHys's **Rules** page (applies to the `default` rule set), or put them in a dedicated rule set assigned to a relay route. If you want each caller to select its own rule set, enable the caller rule-set option on the relay route and send requests with a HysHys client key.

> **Note:** Nordveil's **Possible leaks** detector currently checks HysHys's default-on built-in patterns (email, phone, IPv4, IBAN, payment card, Finnish personal ID, Finnish business ID, and keys/secrets). Names, organisations, and country/telecom pack rules (`eu.imei`, `eu.imsi`) are not flagged by Nordveil's pattern leak detector yet.

## 3. Create the three demo APIs and connect HysHys Relay

**Required (`R`)** fields are validated on ingest (batches are all-or-nothing; extra fields are stored too). **Reportable (`Rep`)** fields can be used in reports and dashboards. Leave personal-data fields **not reportable**, because records with an anonymization placeholder (such as `<EMAIL_1>`) in a field used by a report are excluded from that report.

For each sample API below:
1. In Nordveil, either import **[docs/demo-config.json](demo-config.json)** under **Settings > Import configuration** (adds all three APIs already released plus the starter templates), or create each API manually under **APIs > New API** and click **Release**. Then open each API and create a **Client token** (`nv_...`). The agent picks up releases and token revocations within 5 seconds.
2. In HysHys, open **Relay routes** and add a route targeting Nordveil inside Docker:
   - Target URL: `http://host.docker.internal:6101/v1/ingest/<api-slug>`
   - Method: `POST`
   - Note: HysHys's Relay routes page may show internal container port `8792` in examples. From your computer (outside Docker), always send to port **`6112`**: `http://localhost:6112/r/<route-id>`.

### 1. Sales data-api (`sales-data-api`, route `sales`)

| Field | Type | R | Rep | Personal data |
|---|---|---|---|---|
| `order_id` | string | yes | | |
| `order_date` | datetime | yes | yes | |
| `office` | string | yes | yes | |
| `product` | string | yes | yes | |
| `quantity` | integer | yes | yes | |
| `amount` | decimal (2) | yes | yes | |
| `channel` | string | | yes | |
| `customer_name` | string | | | name |
| `customer_email` | string | | | email |
| `customer_phone` | string | | | phone |
| `iban` | string | | | IBAN |

Sample JSON:

```json
{
  "order_id": "SO-10001",
  "order_date": "2026-12-07T10:15:00+02:00",
  "office": "Helsinki",
  "product": "Gateway",
  "quantity": 3,
  "amount": 1249.50,
  "channel": "web",
  "customer_name": "Matti Esimerkki",
  "customer_email": "matti@example.com",
  "customer_phone": "+358401234567",
  "iban": "FI2112345600000785"
}
```

Send through HysHys Relay (bash):

```bash
curl -X POST http://localhost:6112/r/sales \
  -H "Authorization: Bearer <nordveil-client-token>" \
  -H "Content-Type: application/json" \
  -d '{"order_id":"SO-10001","order_date":"2026-12-07T10:15:00+02:00","office":"Helsinki","product":"Gateway","quantity":3,"amount":1249.50,"channel":"web","customer_name":"Matti Esimerkki","customer_email":"matti@example.com","customer_phone":"+358401234567","iban":"FI2112345600000785"}'
```

Send through HysHys Relay (PowerShell):

```powershell
$headers = @{ Authorization = 'Bearer <nordveil-client-token>' }
$body = '{"order_id":"SO-10001","order_date":"2026-12-07T10:15:00+02:00","office":"Helsinki","product":"Gateway","quantity":3,"amount":1249.50,"channel":"web","customer_name":"Matti Esimerkki","customer_email":"matti@example.com","customer_phone":"+358401234567","iban":"FI2112345600000785"}'
Invoke-RestMethod -Method Post -Uri 'http://localhost:6112/r/sales' -Headers $headers -ContentType 'application/json' -Body $body
```

### 2. Ticket data-api (`ticket-data-api`, route `tickets`)

| Field | Type | R | Rep | Personal data |
|---|---|---|---|---|
| `ticket_id` | string | yes | | |
| `created_at` | datetime | yes | yes | |
| `priority` | string | yes | yes | |
| `status` | string | yes | yes | |
| `category` | string | yes | yes | |
| `team` | string | yes | yes | |
| `resolution_minutes` | integer | | yes | |
| `sla_met` | boolean | | yes | |
| `requester_name` | string | | | name |
| `requester_email` | string | | | email |
| `description` | string | | | free text: IP, phone |

Sample JSON:

```json
{
  "ticket_id": "INC-20001",
  "created_at": "2026-12-07T09:02:00+02:00",
  "priority": "P2",
  "status": "Resolved",
  "category": "Network",
  "team": "Service Desk",
  "resolution_minutes": 95,
  "sla_met": true,
  "requester_name": "Liisa Testaaja",
  "requester_email": "liisa@example.com",
  "description": "VPN fails from 192.0.2.10, call me on +358501234567"
}
```

A masked `description` contains both placeholders and normal text, so Nordveil's anonymization check classifies it as **Partly anonymized**.

Send through HysHys Relay (bash):

```bash
curl -X POST http://localhost:6112/r/tickets \
  -H "Authorization: Bearer <nordveil-client-token>" \
  -H "Content-Type: application/json" \
  -d '{"ticket_id":"INC-20001","created_at":"2026-12-07T09:02:00+02:00","priority":"P2","status":"Resolved","category":"Network","team":"Service Desk","resolution_minutes":95,"sla_met":true,"requester_name":"Liisa Testaaja","requester_email":"liisa@example.com","description":"VPN fails from 192.0.2.10, call me on +358501234567"}'
```

Send through HysHys Relay (PowerShell):

```powershell
$headers = @{ Authorization = 'Bearer <nordveil-client-token>' }
$body = '{"ticket_id":"INC-20001","created_at":"2026-12-07T09:02:00+02:00","priority":"P2","status":"Resolved","category":"Network","team":"Service Desk","resolution_minutes":95,"sla_met":true,"requester_name":"Liisa Testaaja","requester_email":"liisa@example.com","description":"VPN fails from 192.0.2.10, call me on +358501234567"}'
Invoke-RestMethod -Method Post -Uri 'http://localhost:6112/r/tickets' -Headers $headers -ContentType 'application/json' -Body $body
```

### 3. Mobile connection data-api (`mobile-connection-data-api`, route `mobile`)

| Field | Type | R | Rep | Personal data |
|---|---|---|---|---|
| `event_id` | string | yes | yes | |
| `start_time` | datetime | yes | yes | |
| `connection_type` | string | yes | yes | |
| `network` | string | yes | yes | |
| `region` | string | yes | yes | |
| `duration_seconds` | integer | | yes | |
| `data_mb` | decimal (3) | | yes | |
| `dropped` | boolean | | yes | |
| `msisdn` | string | | | phone number |
| `imsi` | string | | | IMSI |
| `imei` | string | | | IMEI |
| `ip_address` | string | | | IPv4 |

Sample JSON:

```json
{
  "event_id": "CDR-30001",
  "start_time": "2026-12-07T08:45:12+02:00",
  "connection_type": "data",
  "network": "5G",
  "region": "Uusimaa",
  "duration_seconds": 340,
  "data_mb": 18.254,
  "dropped": false,
  "msisdn": "+358441234567",
  "imsi": "244120000000001",
  "imei": "490154203237518",
  "ip_address": "198.51.100.23"
}
```

Send through HysHys Relay (bash):

```bash
curl -X POST http://localhost:6112/r/mobile \
  -H "Authorization: Bearer <nordveil-client-token>" \
  -H "Content-Type: application/json" \
  -d '{"event_id":"CDR-30001","start_time":"2026-12-07T08:45:12+02:00","connection_type":"data","network":"5G","region":"Uusimaa","duration_seconds":340,"data_mb":18.254,"dropped":false,"msisdn":"+358441234567","imsi":"244120000000001","imei":"490154203237518","ip_address":"198.51.100.23"}'
```

Send through HysHys Relay (PowerShell):

```powershell
$headers = @{ Authorization = 'Bearer <nordveil-client-token>' }
$body = '{"event_id":"CDR-30001","start_time":"2026-12-07T08:45:12+02:00","connection_type":"data","network":"5G","region":"Uusimaa","duration_seconds":340,"data_mb":18.254,"dropped":false,"msisdn":"+358441234567","imsi":"244120000000001","imei":"490154203237518","ip_address":"198.51.100.23"}'
Invoke-RestMethod -Method Post -Uri 'http://localhost:6112/r/mobile' -Headers $headers -ContentType 'application/json' -Body $body
```

### Optional: trigger anonymization and data quality findings

To show **Not anonymized**, **Possible leaks**, **duplicate**, and **min** violations during a live demo, send one fictional record **directly to Nordveil** (bypassing HysHys on port `6101`):

```bash
curl -X POST http://localhost:6101/v1/ingest/sales-data-api \
  -H "Authorization: Bearer <nordveil-client-token>" \
  -H "Content-Type: application/json" \
  -d '{"order_id":"SO-10001","order_date":"2026-12-07T10:20:00+02:00","office":"Oulu","product":"Sensor","quantity":-1,"amount":-5.00,"channel":"web","customer_name":"Testi Henkilo","customer_email":"leak.test@example.com","customer_phone":"+358501112233","iban":"FI2112345600000785"}'
```

```powershell
$headers = @{ Authorization = 'Bearer <nordveil-client-token>' }
$body = '{"order_id":"SO-10001","order_date":"2026-12-07T10:20:00+02:00","office":"Oulu","product":"Sensor","quantity":-1,"amount":-5.00,"channel":"web","customer_name":"Testi Henkilo","customer_email":"leak.test@example.com","customer_phone":"+358501112233","iban":"FI2112345600000785"}'
Invoke-RestMethod -Method Post -Uri 'http://localhost:6101/v1/ingest/sales-data-api' -Headers $headers -ContentType 'application/json' -Body $body
```

## 4. Demo walkthrough

1. **HysHys Overview & Traffic (`http://localhost:6110`):** show the incoming requests logged as **Relay** with the rule set applied and the masked value counts.
2. **Nordveil Records (`http://localhost:6100` → APIs → `sales-data-api`):** open the incoming records table and click a record to show placeholders (`<EMAIL_1>`, `<PHONE_1>`, `<IBAN_1>`) instead of personal data.
3. **Reports & Dashboards:** build a report (e.g. sum of `amount` grouped by `office`, notice personal-data fields are not offered), export CSV, and place two saved reports on a dashboard with a 5 s refresh and a dashboard-wide date range override. Optionally sign in as a **Reporter** or **Viewer** to show role limits.
4. **Anonymization check (`#/anon`, admin only):**
   - Run the imported **Sales data** template on `sales-data-api` (or create a check on `ticket-data-api` to show **Partly anonymized** prose in `description`).
   - Walk through the 100% status bar, time chart, **Accepted tags** / **Unexpected tag type**, **Tags and rules**, and **Possible leaks**.
   - Expand the **Not anonymized** messages tab to inspect the stored raw record (admin only), save a result, and use **Compare** against a second saved run.
5. **Data quality check (`#/dq`, admin only):**
   - Run the imported **Sales data quality** template (or click **Data quality** on the API page to see rules suggested automatically from the schema and existing values).
   - Tag-only values are counted as **Skipped** rather than failing string rules, and **Problems found** explains each failed rule (`min`, `duplicate`, etc.) in words.
   - Save a template and compare saved runs just like in the anonymization check.

## 5. Updating and stopping

Run inside each repository folder (`nordveil` uses `-f deploy/docker-compose.yml`, `hyshys` uses the default `docker-compose.yml`):

```bash
git pull
docker compose -f deploy/docker-compose.yml up -d --build   # nordveil
docker compose up -d --build                                 # hyshys
```

Stop containers (data stays in Docker volumes):

```bash
docker compose -f deploy/docker-compose.yml down             # nordveil
docker compose down                                          # hyshys
```

Add `-v` to `down` only if you want to delete the stored databases and start empty.
