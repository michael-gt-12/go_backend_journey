## Quick start (Docker)

Requires Git and Docker Desktop (running). From `Tasks/Task_10/task_manager`:

```powershell
copy .env.example .env      # macOS/Linux: cp .env.example .env
docker compose up --build -d
curl.exe -i http://localhost:8080/healthz   # macOS/Linux: curl
```

Expected: `200 OK` with `{"status":"ok"}`. The first build can take a few minutes.
The values in `.env.example` are for local use only.

More details: [docs/docker.md](docs/docker.md)
