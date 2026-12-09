#!/usr/bin/env bash
# Smoke test for the live Task Manager API.
# Usage: bash scripts/smoke_test.sh https://go-backend-journey.onrender.com
# (or set BASE_URL). Exits non-zero on the first unexpected result.

set -u

BASE_URL="${1:-${BASE_URL:-}}"
if [ -z "$BASE_URL" ]; then
  echo "usage: $0 <base-url>" >&2
  exit 2
fi
BASE_URL="${BASE_URL%/}"

TMP_BODY="$(mktemp)"
trap 'rm -f "$TMP_BODY"' EXIT

fail() {
  echo "FAIL: $1" >&2
  if [ -s "$TMP_BODY" ]; then
    echo "--- response body ---" >&2
    cat "$TMP_BODY" >&2
    echo >&2
  fi
  exit 1
}

# request METHOD PATH "ALLOWED_STATUSES (space separated)" [JSON_BODY] [BEARER_TOKEN]
# Sets STATUS and reads the response body from $TMP_BODY.
request() {
  local method="$1" path="$2" allowed="$3" data="${4:-}" token="${5:-}"
  local args=(-sS --max-time 30 -o "$TMP_BODY" -w '%{http_code}' -X "$method")
  if [ -n "$data" ]; then
    args+=(-H 'Content-Type: application/json' -d "$data")
  fi
  if [ -n "$token" ]; then
    args+=(-H "Authorization: Bearer $token")
  fi
  STATUS="$(curl "${args[@]}" "$BASE_URL$path")" || fail "$method $path: curl error"
  for ok in $allowed; do
    if [ "$STATUS" = "$ok" ]; then
      echo "ok   $method $path -> $STATUS"
      return 0
    fi
  done
  fail "$method $path: got $STATUS, expected one of: $allowed"
}

# json_field NAME: first string value for "NAME" in the last response body.
json_field() {
  sed -n 's/.*"'"$1"'"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' "$TMP_BODY" | head -n 1
}

# json_id: the "id" value, whether it is a string or a number.
json_id() {
  local v
  v="$(json_field id)"
  if [ -z "$v" ]; then
    v="$(sed -n 's/.*"id"[[:space:]]*:[[:space:]]*\([0-9][0-9]*\).*/\1/p' "$TMP_BODY" | head -n 1)"
  fi
  echo "$v"
}

# 1. Wait for /healthz (free Render services sleep; wake-up takes about a minute).
echo "Waiting for $BASE_URL/healthz (up to 2 minutes)..."
deadline=$((SECONDS + 120))
until [ "$(curl -sS --max-time 10 -o /dev/null -w '%{http_code}' "$BASE_URL/healthz" 2>/dev/null)" = "200" ]; do
  if [ "$SECONDS" -ge "$deadline" ]; then
    fail "/healthz did not return 200 within 2 minutes"
  fi
  sleep 5
done
echo "ok   GET /healthz -> 200"

# 2. Register a unique user.
USERNAME="smoke_$(date +%s)_$RANDOM"
PASSWORD="SmokeTest123!"
CREDS="{\"username\":\"$USERNAME\",\"password\":\"$PASSWORD\"}"
request POST /register "200 201" "$CREDS"

# 3. Login.
request POST /login "200" "$CREDS"
ACCESS="$(json_field access_token)"
REFRESH="$(json_field refresh_token)"
[ -n "$ACCESS" ] || fail "login returned no access_token"
[ -n "$REFRESH" ] || fail "login returned no refresh_token"

# 4. Create a task.
if DUE="$(date -u -d '+1 day' +%Y-%m-%dT%H:%M:%SZ 2>/dev/null)"; then :; else
  DUE="$(date -u -v+1d +%Y-%m-%dT%H:%M:%SZ)"
fi
TASK="{\"title\":\"Smoke test task\",\"description\":\"created by smoke_test.sh\",\"due_date\":\"$DUE\",\"status\":\"pending\"}"
request POST /tasks "200 201" "$TASK" "$ACCESS"
TASK_ID="$(json_id)"
[ -n "$TASK_ID" ] || fail "created task has no id"

# 5. List tasks and find the new one.
request GET /tasks "200" "" "$ACCESS"
grep -q "$TASK_ID" "$TMP_BODY" || fail "created task $TASK_ID not found in GET /tasks"
echo "ok   task $TASK_ID is in the list"

# 6. Refresh (rotation).
request POST /refresh "200" "{\"refresh_token\":\"$REFRESH\"}"
NEW_ACCESS="$(json_field access_token)"
NEW_REFRESH="$(json_field refresh_token)"
[ -n "$NEW_ACCESS" ] || fail "refresh returned no access_token"
[ -n "$NEW_REFRESH" ] || fail "refresh returned no refresh_token"
[ "$NEW_REFRESH" != "$REFRESH" ] || fail "refresh token was not rotated"

# 6b. The old refresh token must no longer work.
request POST /refresh "401" "{\"refresh_token\":\"$REFRESH\"}"

# 6c. The new access token must work.
request GET /tasks "200" "" "$NEW_ACCESS"

# 7. Logout (idempotent, 204).
request POST /logout "204" "{\"refresh_token\":\"$NEW_REFRESH\"}"

echo
echo "SMOKE TEST PASSED against $BASE_URL"