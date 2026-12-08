# Redis in the Task Manager (Task 11)

Redis runs as the `redis` service in `docker-compose.yml` (`redis:8-alpine`, not
published to the host). The API reaches it through `REDIS_URL`
(`redis://redis:6379/0`). It is used for three separate jobs:

1. **Cache** for task reads (`GET /tasks`, `GET /tasks/:id`)
2. **Rate limiting** (fixed window counters)
3. **Refresh tokens** (login sessions)

All three share one go-redis client with short timeouts (see "Failure behaviour").

## Keys and TTLs

| Key pattern | Value | TTL | Written by |
| --- | --- | --- | --- |
| `task:{taskID}` | the task as JSON | 60s | `GetByID` on a cache miss |
| `tasks:ver:{userID}` | integer version of that user's lists | none | `INCR` after every write to that user's tasks |
| `tasks:list:{userID}:v{N}:status={s}:page={p}:limit={l}` | `{"tasks":[...],"total":n}` | 60s | `List` on a cache miss |
| `rl:{scope}:{identity}:{windowStartUnix}` | request counter | the window (1 minute) | rate limit middleware |
| `refresh:{sha256(token)}` | user ID | `REFRESH_TOKEN_TTL` (default 7 days) | login and refresh |

- `scope` is `api` (protected routes, `/refresh`, `/logout`) or `auth` (`/login`, `/register`).
- `identity` is `user:{id}` for logged-in requests and `ip:{address}` otherwise.
- **Admin lists are never cached.** An admin sees every user's tasks, so one
  write by anyone would have to invalidate the admin list; skipping the cache
  is simpler and admins are few.

## Cache invalidation: the version-key trick

A user's list can be cached under many keys (every combination of `status`,
`page` and `limit`). Deleting all of them after a write would need `SCAN` or a
set of keys to track. Instead every list key contains the user's current
version number:

```
tasks:ver:u1 = 3   ->   list keys look like tasks:list:u1:v3:...
```

On any write to u1's tasks (create, update, delete, reminder status change,
reassign) the API runs `INCR tasks:ver:u1`. The next read builds a `v4` key,
misses, and loads fresh data from Postgres. The old `v3` keys are never read
again and disappear by themselves when their 60s TTL runs out.

- Invalidation is **one `INCR`**, no matter how many pages were cached.
- Single tasks (`task:{id}`) are simply deleted with `DEL` after a write.
- Reassign bumps the version of **both** users and deletes the moved tasks.

**Known limitation:** if Redis is down at the moment of a write, the `INCR` fails
(it is only logged) and readers may see stale data for up to 60s, the TTL.

## Refresh tokens

- On login (and on every refresh) the API creates 32 random bytes from
  `crypto/rand`, encodes them as base64url and gives this raw token to the client.
- Redis stores only `refresh:{sha256(token)}` -> user ID. A Redis dump or a log
  line with the key cannot be turned back into a working token. SHA-256 is enough
  (bcrypt is not needed) because the token is random, not a guessable password.
- **Rotation:** `POST /refresh` uses `GETDEL`, which reads and deletes the key in
  one atomic command. The old token works exactly once; two parallel refreshes
  with the same token cannot both succeed.
- **Logout:** `POST /logout` deletes the key. Logging out twice is fine (204).
- **Expiry:** the key's TTL is the token lifetime; Redis removes it automatically.
- The access token (JWT, 15 minutes) is not stored anywhere. After logout it
  stays valid until it expires, which is why its lifetime is short.

## Failure behaviour (what happens when Redis is down)

The client uses a 200ms dial/read/write timeout and no retries, so a Redis
outage costs each request at most a few hundred milliseconds instead of hanging.

| Feature | When Redis is down | Why |
| --- | --- | --- |
| Cache | **fail open**: read straight from Postgres | The cache only makes things faster; the database is the source of truth |
| Rate limiter | **fail open**: request is allowed, warning logged | Blocking every user because the limiter is down would be a self-made outage |
| Refresh tokens | **fail closed**: `/login`, `/refresh`, `/logout` return 500 | A token that can't be stored can't be checked or revoked later. Existing access tokens keep working until they expire |

## What happens to Redis data on restart

The compose file does not configure persistence, so Redis runs with the image
defaults: RDB snapshots on (`save 3600 1 300 100 60 10000`), AOF off, data in
the container's `/data` directory (an anonymous volume, not a named one).

| Action | Effect |
| --- | --- |
| `docker compose restart redis` / `stop` + `start` | Same container, Redis saves a snapshot on shutdown and loads it again: data survives |
| `docker compose down` then `up` | New container and a new anonymous volume: **all Redis data is gone** |
| Redis crash (no clean shutdown) | Writes since the last snapshot are lost |

What losing the data means:

- **Cache:** harmless. The next requests are misses and refill it.
- **Rate limit counters:** harmless. Everyone gets a fresh window.
- **Refresh tokens:** every user is logged out once their access token expires
  and has to log in again. Annoying, but safe (nothing is wrongly accepted).

For production, where refresh tokens should survive restarts, give Redis a
named volume and turn on AOF (`appendonly yes`, `appendfsync everysec`): at most
about one second of writes is lost on a crash.

Check the current settings with:

```powershell
docker compose exec redis redis-cli CONFIG GET save
docker compose exec redis redis-cli CONFIG GET appendonly
```

## Useful commands

```powershell
docker compose exec redis redis-cli --scan --pattern "tasks:*"     # cached lists and versions
docker compose exec redis redis-cli --scan --pattern "refresh:*"   # active sessions (hashes only)
docker compose exec redis redis-cli TTL <key>                       # seconds left
docker compose exec redis redis-cli FLUSHALL                        # empty Redis (logs everyone out)
```
