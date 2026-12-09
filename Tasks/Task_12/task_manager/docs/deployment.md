# Deployment (Render)

Live API: https://go-backend-journey.onrender.com
Health check: https://go-backend-journey.onrender.com/healthz

## Architecture

```
git push (main)
   |
   v
GitHub Actions CI  (go vet, go test -race with Postgres + Redis, govulncheck, docker build)
   |  all checks pass
   v
Render auto-deploy ("After CI Checks Pass")
   |
   v
Docker web service (Frankfurt)  --internal URL-->  Render Postgres (Frankfurt)
                                --internal URL-->  Render Key Value / Redis (Frankfurt)
```

All three services are on the Render **free plan**, in the **Frankfurt** region, and were created on **2026-12-08**.

## Services

| Service            | Type                                | Plan | Region    | Notes                                                        |
| ------------------ | ----------------------------------- | ---- | --------- | ------------------------------------------------------------ |
| go-backend-journey | Docker web service                  | Free | Frankfurt | Built from the repo Dockerfile; health check path `/healthz` |
| Postgres           | Render Postgres                     | Free | Frankfurt | Reached through the internal URL                             |
| Key Value          | Render Key Value (Redis-compatible) | Free | Frankfurt | Reached through the internal URL                             |

## Environment variables

Set in the Render dashboard (Environment tab). Values are never committed.

| Variable       | Purpose                    | Where it comes from                                           |
| -------------- | -------------------------- | ------------------------------------------------------------- |
| `DATABASE_URL` | Postgres connection string | Render Postgres **internal** URL                              |
| `REDIS_URL`    | Redis connection string    | Render Key Value **internal** URL                             |
| `JWT_SECRET`   | Signs access tokens        | Random value, 32+ random bytes, stored only in Render         |
| `PORT`         | HTTP port                  | Provided by Render (defaults to 10000); the app binds 0.0.0.0 |

Other settings (token lifetimes, rate limits, reminder settings, `DB_DRIVER`) use defaults in code. See `.env.example` for the full list.

## Migrations

Migrations run from the application at startup (golang-migrate in `main`, before the server starts listening), because Render's pre-deploy command is documented only for paid services.

- Running them repeatedly is safe: already-applied migrations are skipped.
- If a migration fails, the app logs a clear error and exits. The new deploy then fails its health check and Render keeps serving the previous version.

## Deploying

- **Automatic:** a push to `main` triggers CI. Auto-Deploy is set to **After CI Checks Pass**, so a commit deploys only when every check succeeds. A failing check means no deploy.
- **Manual:** Render dashboard, service, Manual Deploy.
- **After a deploy:** run `bash scripts/smoke_test.sh https://go-backend-journey.onrender.com`.

## Rollback

In the Render dashboard, open the service and redeploy a previous known-good commit (Manual Deploy, Deploy a specific commit). Alternatively, revert the bad commit on `main` and let the pipeline redeploy.

## Logs

Render dashboard, service, **Logs** tab. The startup log shows the migration step and the listening port.

## Free-tier behaviour and limits

- **Cold start:** the free web service spins down after about 15 minutes without traffic. The next request can take about a minute while it wakes up. The smoke test retries `/healthz` for up to 2 minutes for this reason.
- **Free Postgres expires 30 days after creation.** Created 2026-12-08, so it expires around **2027-01-07**, followed by a 14-day grace period (until about 2027-01-21) before deletion. Plan: re-create the database and re-seed it, or upgrade, before the expiry date. Keep a seed or smoke script handy.
- **Key Value is in-memory only.** Data is lost on restart. That is acceptable here: it holds cache entries, rate-limit counters and refresh tokens, so users simply log in again after a restart.
- **Instance hours:** free web services share 750 free instance hours per month per workspace.
- Render states that free instances are not meant for production use. This deployment is a portfolio project.

## Security checklist

Tick each item only when you can show it.

- [x] HTTPS only (provided by Render)
- [x] `JWT_SECRET`, `DATABASE_URL` and `REDIS_URL` exist only in Render's environment settings
- [x] Database and Redis reached through their internal URLs
- [x] Rate limiting active (Redis fixed window, fails open if Redis is down)
- [x] Dependency vulnerabilities checked: `govulncheck` runs in CI
- [x] No secrets in the repository history or in logs (verify: search the repo and the Render logs)
- [ ] CORS: no browser client calls this API yet, so no CORS configuration is needed. Revisit when a frontend is added.

## Smoke test

`scripts/smoke_test.sh <base-url>` checks, in order: `/healthz`, register, login, create task, list tasks, refresh (and that the old refresh token is rejected), and logout. It exits non-zero on any unexpected status.
