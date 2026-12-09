## Task 12: Live deployment on Render

[![CI](https://github.com/michael-gt-12/go_backend_journey/actions/workflows/task12-ci.yml/badge.svg)](https://github.com/michael-gt-12/go_backend_journey/actions/workflows/task12-ci.yml)

**Live API:** https://go-backend-journey.onrender.com

**Health check:** https://go-backend-journey.onrender.com/healthz

**Postman docs:** https://www.postman.com/micha-abi1210-1228889/task-manager-api-deployed/collection/57227945-02291714-8929-4842-b612-1d74f83bf0c5?action=share&source=copy-link&creator=57227945

> Heads up: this runs on Render's free plan. After about 15 minutes without traffic the service sleeps, so the first request can take around a minute to wake it up.

### Architecture

The Go (Gin) Task Manager API runs as a Docker web service on Render in Frankfurt. It uses a managed Render Postgres database for persistence and a Render Key Value (Redis-compatible) instance for caching, rate limiting and refresh tokens, both reached through internal URLs. Migrations run at application startup, and secrets live only in Render's environment settings.

### Pipeline

```
push to main -> GitHub Actions (vet, test -race with Postgres + Redis, govulncheck, docker build)
             -> Render auto-deploy (only after checks pass)
             -> scripts/smoke_test.sh against the live URL
```

### Run the smoke test

```
bash scripts/smoke_test.sh https://go-backend-journey.onrender.com
```

### Free-tier caveats

- The free Postgres expires 30 days after creation (created 2026-12-08), followed by a 14-day grace period.
- Key Value data is not persisted and is lost on restart.
- Full details, rollback steps and the security checklist: [docs/deployment.md](docs/deployment.md)
