# Docker setup

## Architecture

```
client --8080--> api ----5432----> db (postgres:17-alpine) --> volume pgdata
                  |                 ^
                  |   migrate (runs once)
                  +------6379-----> redis (redis:8-alpine)   cache, rate limits, refresh tokens
```

Start order: `db` and `redis` healthy → `migrate` exits 0 → `api` starts.
Postgres and Redis are not published to the host. Redis details: `docs/redis.md`.

## Environment variables

| Variable            | Purpose                              | Example          |
| ------------------- | ------------------------------------ | ---------------- |
| POSTGRES_USER       | Database user                        | taskuser         |
| POSTGRES_PASSWORD   | Database password                    | change_me        |
| POSTGRES_DB         | Database name                        | taskmanager      |
| DB_DRIVER           | postgres or mongo                    | postgres         |
| DATABASE_URL        | API connection string (host is `db`) | see .env.example |
| TEST_DATABASE_URL   | Integration tests                    | see .env.example |
| DB_MAX_CONNS        | Pool size                            | 10               |
| MONGO_URI, MONGO_DB | MongoDB settings                     | see .env.example |
| PORT                | API port                             | 8080             |
| JWT_SECRET          | Token signing key                    | set your own     |
| REMINDER_INTERVAL   | Scheduler tick                       | 5s               |
| REMINDER_WINDOW     | How far ahead to look                | 3m               |
| REMINDER_WORKERS    | Worker count                         | 3                |
| REMINDER_QUEUE_SIZE | Job channel size                     | 100              |
| REDIS_URL           | Redis connection (host is `redis`)   | redis://redis:6379/0 |
| ACCESS_TOKEN_TTL    | JWT access token lifetime            | 15m              |
| REFRESH_TOKEN_TTL   | Refresh token lifetime               | 168h             |
| RATE_LIMIT_PER_MINUTE      | Per-user limit, protected routes | 60          |
| RATE_LIMIT_AUTH_PER_MINUTE | Per-IP limit, login/register     | 5           |

## Common commands

```powershell
docker compose up --build -d
docker compose ps -a
docker compose logs api --tail 30
docker compose logs migrate
docker compose exec db psql -U taskuser -d taskmanager
docker compose stop api
docker compose down       # keeps data
docker compose down -v    # deletes data
```

## Image size

| Build                           | Disk    | Content |
| ------------------------------- | ------- | ------- |
| Single stage (Dockerfile.naive) | 2.17 GB | 545 MB  |
| Multi-stage (Dockerfile)        | 52.6 MB | 14.3 MB |

```powershell
docker build -f Dockerfile.naive -t task-manager:naive .
docker build -t task-manager:multi .
docker images
```

## Persistence check

Data survived `docker compose down` and was removed by `docker compose down -v`.

## Graceful shutdown check

`docker compose stop api` ended with `Exited (0)`:

```
shutdown: signal received
shutdown: http server stopped
scheduler: stopping, closing jobs channel
shutdown: scheduler stopped, jobs channel closed
worker 2: jobs channel closed, exiting
worker 3: jobs channel closed, exiting
worker 1: jobs channel closed, exiting
shutdown: workers finished
shutdown: postgres pool closed
shutdown: bye
```

## Troubleshooting

- **Duplicate DATABASE_URL:** the later line wins. Use TEST_DATABASE_URL for tests.
- **Second copy reuses old data:** folders with the same name share a Compose project name. Use `docker compose -p <name>`.
