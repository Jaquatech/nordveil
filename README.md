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

Open http://localhost:6100 and sign in with `ADMIN_USER` and `ADMIN_PASSWORD` from `deploy\.env`. Create an API, release it, create a client token, and watch records arrive.

On an API's page you can also:
- **Edit** its name and fields. Changes take effect after you release the API; records already received are not changed.
- **Revoke** a client token. It stops working within 5 seconds.
- **Delete** the API. This removes it, its client tokens and all its records permanently.

## Sign in to core

The first administrator is created at startup, while the database has no users, from `ADMIN_USER` (`admin`) and `ADMIN_PASSWORD` in `deploy\.env`. The UI above uses the same account. To sign in with curl:

1. Save the body as `login.json`: `{"username":"admin","password":"<ADMIN_PASSWORD from deploy\.env>"}`
2. Run `curl.exe -c nv.txt -H "X-Nordveil: 1" -H "Content-Type: application/json" --data-binary @login.json http://127.0.0.1:6100/api/auth/login`
3. Call admin routes with the saved cookie: `curl.exe -b nv.txt http://127.0.0.1:6100/api/apis`

Delete `login.json` and `nv.txt` when you are done. Sessions last 12 hours. `POST /api/auth/logout` ends one.

- `ADMIN_PASSWORD` is used only when no user exists yet. Changing it later does nothing, and there is no password change yet.
- After editing `deploy\.env`, run `docker compose -f deploy\docker-compose.yml up -d` to apply it.
- Set `COOKIE_SECURE=true` only when core is served over HTTPS.

Code map and rules: [AGENTS.md](AGENTS.md).
