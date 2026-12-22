# Anonymization verification and HysHys rules

Nordveil works with [HysHys](https://github.com/Jaquatech/hyshys) to keep personal data and secrets out of analytics storage and reports.

![Data is masked first, then stored and analysed](hyshys-demo-flow.png)

## How placeholder tracking works

When records arrive at `POST /v1/ingest/{slug}`, the ingest agent scans every string value for placeholder tokens matching `<LABEL_N>` (for example `<EMAIL_1>`, `<PHONE_1>`, `<IBAN_1>`, `<IMEI_1>`). Fields holding a placeholder are recorded per row in `tagged_fields`.

- Reports automatically exclude rows where a field used by the report is tagged.
- Live **Incoming records** dashboard tiles never show raw personal values — they show optional reportable summary values (omitted for viewers) and green `<LABEL_N>` chips.

## Field classification statuses

Each field chosen in an **Anonymization** check is classified per record:

| Status | Meaning |
|---|---|
| **Anonymized (`ok`)** | Value contains only placeholder tags (and matches expected tag types if configured) |
| **Partly anonymized (`partial`)** | Value contains a tag mixed with plain text, or an unexpected tag label |
| **Not anonymized (`failed`)** | Value contains no placeholder tag |
| **Missing (`missing`)** | Field is absent, null, or empty |

## HysHys 0.6.0 rule catalogue & leak detection

Nordveil embeds the HysHys 0.6.0 rule catalogue (`GET /api/anon/labels`, 29 tag types):

- **Expected tag types:** Restrict a field to specific labels such as `EMAIL` or `IBAN`. Any tag outside the list is counted as `partial` and reported under **Unexpected tag type**.
- **Possible leaks:** Failed and partial values are scanned for default-on built-in patterns (email, phone, IPv4, IBAN, payment card, Finnish personal ID, Finnish business ID, JWT, API key, AWS key, private key, and secret assignments). Only labels and counts are returned in the summary.
- **Role separation:** `viewer` and `reporter` roles can open saved anonymization reports (aggregate counts and charts only). Running checks, managing templates, and inspecting raw failed messages (`POST /api/anon/records`) are strictly **Admin** only.
