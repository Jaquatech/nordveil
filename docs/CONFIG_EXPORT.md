# Configuration export and import

Move APIs, saved reports, dashboards, and anonymization/data quality templates between Nordveil installations from **Administration → Settings**.

## What is included

- **APIs** (slug, display name, draft fields, and released schema fields)
- **Reports** (name, API slug, and full definition including menu group)
- **Dashboards** (name, description, refresh interval, default range, and tiles)
- **Anonymization templates**
- **Data quality templates**

## What is never included

- Users, display names, roles, or password hashes
- Client ingest tokens (`nv_...`) or token hashes
- Active sessions
- Saved anonymization/data quality run results
- Stored records in ClickHouse

After importing into a new environment, create new client tokens for each API and add users on **Administration → Users**.

## Safe, additive import

1. Choose a JSON file exported from Nordveil (such as `docs/demo-config.json`).
2. Nordveil previews every entry as **Add**, **Skip** (already exists), or **Cannot import** before changing anything.
3. Click **Import** to insert only missing items inside a single PostgreSQL transaction. Existing APIs, reports, dashboards, and templates are never overwritten or deleted.

> **Note:** Report filters and data quality `allowed` lists may contain values you typed or accepted. Review an exported JSON file before sharing it outside your team.
