# Real-world use cases and HysHys data flow

Point any IoT device, webhook, backend service, or monitoring agent at a Nordveil endpoint and get live dashboards, data quality verification, and optional HysHys anonymization in minutes.

![Nordveil overview: define an API, send data, analyse and verify it](nordveil-overview.png)

## Six rapid live reporting scenarios

1. **IoT Devices & Industrial Sensors** — Stream smart meters, cold-chain probes, or MQTT-to-HTTP bridges straight to 5-second live dashboards with automatic `min`/`max`/`notFuture` quality checks.
2. **Live Event & Webhook Telemetry** — Capture conference check-ins, SaaS feature events, or payment webhooks (up to 10,000 events/batch) without building an ETL pipeline.
3. **IT Service Desk & Incident SLA** — Monitor open P1/P2 queues, SLA compliance %, and average resolution minutes by team while masking requester PII.
4. **Multi-Office Sales & POS Orders** — Aggregate live revenue with exact `decimal(2)` per-value rounding, KPI period deltas, office bars, and channel donuts.
5. **Telecom & Network Session Probes** — Track 5G/4G throughput (MB), duration, and dropped-session rates by region with `msisdn`/`imsi`/`imei` masked.
6. **Infrastructure & Edge Fleet Health** — Ingest server and router heartbeats; extra undeclared JSON fields are stored safely alongside your released schema.

## 5 HysHys anonymization examples

When records pass through HysHys Relay (`:6112`) before reaching Nordveil Agent (`:6101`):

1. **Smart Meter / IoT:** `tech_email`, `owner_phone`, and `device_ip` → `<EMAIL_1>`, `<PHONE_1>`, `<IPV4_1>`; `power_kw`, `voltage`, and `grid_zone` stay reportable live.
2. **E-Commerce / POS Order:** `customer_name`, `customer_email`, and `iban` → `<NAME_1>`, `<EMAIL_1>`, `<IBAN_1>`; `amount`, `office`, and `product` aggregate with exact decimals.
3. **Service Desk Ticket:** Free-text `"ID 010190-123A locked out"` → `"ID <HETU_1> locked out"`; `priority`, `team`, and `sla_met` power the SLA wallboard.
4. **5G Mobile Probe:** `msisdn`, `imsi`, and `imei` → `<PHONE_1>`, `<IMSI_1>`, `<IMEI_1>`; `network`, `region`, `data_mb`, and `dropped` stay live.
5. **Auth & Payment Event Stream:** `user_email`, `card`, and `api_key` → `<EMAIL_1>`, `<CARD_1>`, `<API_KEY_1>`; latency and status codes are monitored safely without leaking secrets.
