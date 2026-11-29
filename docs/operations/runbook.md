# iqvo-assets-control runbook

Operations notes for the k3s deployment. warehouse-infra deploys the chart in `charts/iqvo-assets-control`
through ArgoCD, with the values from `helm-values/iqvo-assets-control.yaml` in that repo. Its Grafana
dashboard `warehouse-iqvo-assets-control` and the `warehouse-iqvo-assets-control` alert rules link here.

## What runs

| Workload (namespace `warehouse-systems`) | Port | Reached through |
|---|---|---|
| `iqvo-assets-control` (api + import worker) | Service 80 -> 8080 | Kong, `/api/iqvo-assets-control/*` |
| `iqvo-assets-control-mcp` (read-only MCP) | 8090 | Agent Router, `/api/mcp/iqvo-assets-control` (-> `/mcp`) |
| `iqvo-assets-control-frontend` (static UI, nginx) | Service 80 -> 8080 | Nginx web gateway, `http://localhost/assets-control/` |

- The api runs the migrations at boot. It reads `MIGRATIONS_DATABASE_URL` and falls back to `DATABASE_URL`.
  Both come from the `iqvo-assets-control-db` Secret that warehouse-infra's Terraform creates.
- The import worker runs inside the api pod.
  - It claims queued imports with `FOR UPDATE SKIP LOCKED`, so more than one replica is safe.
  - It enqueues a periodic import every `IMPORT_INTERVAL` (default `1h`; `0` means imports run only on request).
  - It enqueues a boot import when no completed snapshot exists.
- Nothing is read from the cluster: every fact comes from GitHub over HTTPS (IQVO/ecosystem plus each
  application repo's `system/` bundle and `contracts/pinned.json`).

## Health

- `GET /healthz`: liveness. It is also the startup probe, which allows up to 60 s for the migrations.
- `GET /readyz`: readiness. It pings the database pool.
- The UI's `/healthz` is answered by its own nginx.
- The mcp pod answers the same `GET /healthz` (`{"status":"ok"}`) as its liveness, readiness and startup probe.

## Common failures

| Symptom | Cause | Action |
|---|---|---|
| api CrashLoopBackOff, log `DATABASE_URL is required` | Secret missing or key renamed | `kubectl -n warehouse-systems get secret iqvo-assets-control-db -o jsonpath='{.data}'`. The keys are `DATABASE_URL` and `MIGRATIONS_DATABASE_URL`. Re-apply the app layer if the Secret is missing. |
| api stuck in startup, migration error in the log | Migration failed or the database is unreachable | Read the log line. Check PgBouncer and Postgres in `warehouse-data`. A failed migration leaves the schema dirty: fix it forward in a new migration, never by hand-editing in place. |
| `/readyz` 503 | Pool cannot reach Postgres | Same checks as above. The pod stays out of the Service until it recovers. |
| Snapshots end `failed`, `failureReason` mentions HTTP 403/429 | GitHub rate limit (anonymous: 60 API calls per hour) | Provide a token. Create a Secret holding `GITHUB_TOKEN` and set `github.existingSecret` in the infra values. Raise `IMPORT_INTERVAL` meanwhile. |
| Snapshots stay `importing` after a pod restart | A replica died mid-import | The worker fails abandoned imports on its next pass. Request a new import afterwards. |
| UI shows "API unreachable" | `config.json` `apiBaseUrl` wrong, Kong route missing, or CORS refused | `curl http://localhost/assets-control/config.json`. Check that `curl -i http://localhost:8000/api/iqvo-assets-control/healthz` answers. Check the preflight `Access-Control-Allow-Origin` (the cors KongPlugin grants `http://localhost`). |

## Routine operations

- Request an import: `curl -X POST http://localhost:8000/api/iqvo-assets-control/v1/snapshots` returns 202
  with a `Location` header. Poll `GET /v1/snapshots/{id}` until it reports `completed` or `failed`.
- Latest snapshot (the fleet model): `GET /v1/snapshots`. Every read takes `?snapshot=<id>|latest`.
- Retention: the last `SNAPSHOT_RETENTION` (default 50) completed snapshots are kept.
- Rollback: revert the image pin in warehouse-infra (`terraform/targets/k3s.images.yaml`) and apply the app.
  Snapshots are immutable, so older binaries keep reading them as long as the schema is compatible.
- Release: the version is declared in git. On develop, run `scripts/bump-version.sh <next>`; it sets
  Chart.yaml `version`/`appVersion` and docker-compose.yml's defaults (images `v<next>`, `MCP_SERVER_VERSION`
  `<next>`). Merge that, then open the develop -> main PR: its `release-version` check refuses a version that is
  already tagged, and the `release` job on main tags exactly `v<appVersion>`. This keeps `docker compose up -d
  --wait` in a release checkout on that release's images, and the MCP card on the chart's version.
