# Nordveil

Data gateway and analytics platform: create APIs, ingest data, report on it in near real time.

## Run locally (Windows, Docker Desktop)

```powershell
powershell -ExecutionPolicy Bypass -File scripts\dev-init.ps1     # once: creates deploy\.env
docker compose -f deploy\docker-compose.yml up -d --build
powershell -ExecutionPolicy Bypass -File scripts\smoke.ps1
```

| Service | Address |
|---|---|
| agent (ingest) | http://127.0.0.1:6101 |
| core (management) | http://127.0.0.1:6100 |
| postgres | 127.0.0.1:6102 |
| clickhouse | 127.0.0.1:6103 |

Stop with `docker compose -f deploy\docker-compose.yml down` (data stays in volumes).

## Use the admin UI

On the **Reports** page, **New report** builds a report on a released API: choose what to show (count, or sum, average, minimum or maximum of a number field), group it by a field or by time (day, week, month or year), filter it, limit it to a date range, and pick a chart. The preview updates as you change it, and can also refresh every 5 seconds to 5 minutes. Save it to come back to it later. **Export CSV** downloads the result on screen as a semicolon-separated file.

On the **Dashboards** page, **New dashboard** puts saved reports side by side as tiles. Add a report, choose half or full width, and set how often the tiles update (off, 5 s, 30 s, 1 min or 5 min). The view can show all time or only today, the last 7 days or the last 30 days; that choice is not saved.

Open http://localhost:6100 and sign in with `ADMIN_USER` and `ADMIN_PASSWORD` from `deploy\.env`. Create an API, release it, create a client token, and watch records arrive.

On an API's page you can also:
- **Edit** its name and fields. Changes take effect after you release the API; records already received are not changed.
- **Data quality** shows, for a chosen window (24 hours, 7 days, 30 days, a year or all time), how complete and valid the received values are, how many records were anonymized, and whether personal data seems to have slipped through (e-mail addresses, personal IDs, phone numbers, IBANs). The checks are pattern-based: they can miss personal data and can flag values that only look like it. Only admins see it. It counts values and shows none.
- **Revoke** a client token. It stops working within 5 seconds.
- **Delete** the API. This removes it, its client tokens and all its records permanently.

## Users and roles

An administrator adds people on the **Users** page, with one of three roles:

- **Admin**: everything, including APIs, client tokens, records and users.
- **Reporter**: builds reports and dashboards, and runs ad hoc queries. Sees only released APIs and their reportable fields.
- **Viewer**: opens dashboards and saved reports, read only. No editor, and no raw sample records.

Changing a role or a password signs that user out everywhere. Nobody can delete their own account, and the last administrator cannot be removed or demoted.

## Sign in to core

The first administrator is created at startup, while the database has no users, from `ADMIN_USER` (`admin`) and `ADMIN_PASSWORD` in `deploy\.env`. The UI above uses the same account. To sign in with curl:

1. Save the body as `login.json`: `{"username":"admin","password":"<ADMIN_PASSWORD from deploy\.env>"}`
2. Run `curl.exe -c nv.txt -H "X-Nordveil: 1" -H "Content-Type: application/json" --data-binary @login.json http://127.0.0.1:6100/api/auth/login`
3. Call admin routes with the saved cookie: `curl.exe -b nv.txt http://127.0.0.1:6100/api/apis`

Delete `login.json` and `nv.txt` when you are done. Sessions last 12 hours. `POST /api/auth/logout` ends one.

- `ADMIN_PASSWORD` is used only when no user exists yet. Changing it later does nothing. To change a password, use **Change password** in the sidebar, or an administrator sets it on the **Users** page.
- After editing `deploy\.env`, run `docker compose -f deploy\docker-compose.yml up -d` to apply it.
- Set `COOKIE_SECURE=true` only when core is served over HTTPS.

Code map and rules: [AGENTS.md](AGENTS.md).
