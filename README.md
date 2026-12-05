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
| agent (ingest) | http://127.0.0.1:8480 |
| core (management) | http://127.0.0.1:8481 |
| postgres | 127.0.0.1:5434 |
| clickhouse | 127.0.0.1:8423 |

Stop with `docker compose -f deploy\docker-compose.yml down` (data stays in volumes).

Code map and rules: [AGENTS.md](AGENTS.md).
