#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
KIDEAD_BIN="$SCRIPT_DIR/kidead"
WEB_DIR="$SCRIPT_DIR/web/dist"
APP_ID="${KIDEA_E2E_APP:-uptime-kuma}"
TEST_PORT="${KIDEA_TEST_PORT:-18088}"
PASS_COUNT=0
FAIL_COUNT=0
KIDEAD_PID=""
TMP_DATA=""
CREATED_APP_DATA=""

log()  { printf '[kidea-e2e] %s\n' "$*"; }
pass() { PASS_COUNT=$((PASS_COUNT + 1)); printf '[PASS] %s\n' "$*"; }
fail() { FAIL_COUNT=$((FAIL_COUNT + 1)); printf '[FAIL] %s\n' "$*" >&2; exit 1; }

require_cmd() {
  command -v "$1" >/dev/null 2>&1 || fail "Missing required command: $1"
}

cleanup() {
  local rc=$?
  set +e
  if [[ -n "$TMP_DATA" && -f "$TMP_DATA/apps/$APP_ID/docker-compose.yml" ]]; then
    docker compose --project-name "$APP_ID" -f "$TMP_DATA/apps/$APP_ID/docker-compose.yml" down -v --remove-orphans >/dev/null 2>&1 || true
  fi
  if [[ -n "$KIDEAD_PID" ]] && kill -0 "$KIDEAD_PID" 2>/dev/null; then
    kill "$KIDEAD_PID" 2>/dev/null || true
    wait "$KIDEAD_PID" 2>/dev/null || true
  fi
  if [[ -n "$CREATED_APP_DATA" && -d "$CREATED_APP_DATA" ]]; then
    rm -rf "$CREATED_APP_DATA" 2>/dev/null || true
  fi
  if [[ -n "$TMP_DATA" && -d "$TMP_DATA" ]]; then
    rm -rf "$TMP_DATA" 2>/dev/null || true
  fi
  printf '\n=== KideaOS Real Docker E2E Summary ===\n'
  printf 'Passed: %d | Failed: %d\n' "$PASS_COUNT" "$FAIL_COUNT"
  exit "$rc"
}
trap cleanup EXIT

log "Checking prerequisites (Docker Engine, Compose v2, curl, python3, release files)..."
require_cmd docker
require_cmd curl
require_cmd python3
docker compose version >/dev/null 2>&1 || fail "Docker Compose v2 plugin is required (docker compose version failed)"
docker info >/dev/null 2>&1 || fail "Docker daemon is not reachable (check 'sudo systemctl start docker' or user docker group)"
[[ -f "$KIDEAD_BIN" ]] || fail "Missing binary: $KIDEAD_BIN"
[[ -f "$WEB_DIR/index.html" ]] || fail "Missing frontend bundle: $WEB_DIR/index.html"
chmod +x "$KIDEAD_BIN"

TMP_DATA="$(mktemp -d /tmp/kidea-e2e-data-XXXXXX)"
COOKIE_JAR="$TMP_DATA/cookies.txt"

if [[ -n "${KIDEA_APPDATA_DIR:-}" ]]; then
  APPDATA_ROOT="$KIDEA_APPDATA_DIR"
  mkdir -p "$APPDATA_ROOT"
elif mkdir -p /DATA/AppData 2>/dev/null && touch /DATA/AppData/.kidea-e2e-write-test 2>/dev/null; then
  rm -f /DATA/AppData/.kidea-e2e-write-test
  APPDATA_ROOT="/DATA/AppData"
else
  APPDATA_ROOT="$TMP_DATA/appdata"
  mkdir -p "$APPDATA_ROOT"
fi
export KIDEA_APPDATA_DIR="$APPDATA_ROOT"

json_eval() {
  local expr="$1"
  local input="$2"
  JSON_INPUT="$input" python3 - "$expr" <<'PY'
import json, os, sys
data = json.loads(os.environ["JSON_INPUT"])
val = eval(sys.argv[1], {"__builtins__": {}}, {"d": data, "len": len, "any": any, "all": all})
if isinstance(val, bool):
    print("true" if val else "false")
elif val is None:
    print("")
else:
    print(val)
PY
}

log "Starting dist-linux/kidead on 127.0.0.1:$TEST_PORT (AppData: $APPDATA_ROOT)..."
"$KIDEAD_BIN" --bind 127.0.0.1 --port "$TEST_PORT" --data-dir "$TMP_DATA" --web-dir "$WEB_DIR" >"$TMP_DATA/kidead.log" 2>&1 &
KIDEAD_PID=$!

BASE_URL="http://127.0.0.1:$TEST_PORT"
READY=0
for _ in $(seq 1 60); do
  if curl -fsS "$BASE_URL/api/auth/status" >/dev/null 2>&1; then
    READY=1
    break
  fi
  sleep 0.25
done
[[ "$READY" -eq 1 ]] || { cat "$TMP_DATA/kidead.log" >&2; fail "kidead failed to become ready"; }

log "Activating first-boot admin session..."
ACT_CODE="$(tr -d '[:space:]' < "$TMP_DATA/activation-code")"
curl -fsS -X POST "$BASE_URL/api/auth/activate" \
  -H 'Content-Type: application/json' \
  -d "{\"code\":\"$ACT_CODE\",\"username\":\"kidea-e2e\",\"password\":\"KideaE2E924\"}" >/dev/null
curl -fsS -c "$COOKIE_JAR" -X POST "$BASE_URL/api/auth/login" \
  -H 'Content-Type: application/json' \
  -d '{"username":"kidea-e2e","password":"KideaE2E924"}' >/dev/null

# ---------------------------------------------------------------------------
# Check 1: GET /api/apps detects real Docker Engine & official store metadata
# ---------------------------------------------------------------------------
APPS_JSON="$(curl -fsS -b "$COOKIE_JAR" "$BASE_URL/api/apps")"
DOCKER_OK="$(json_eval 'd.get("dockerAvailable")' "$APPS_JSON")"
STORE_ID="$(json_eval 'd.get("store", {}).get("id")' "$APPS_JSON")"
GOT_APPDATA="$(json_eval 'd.get("appDataDir")' "$APPS_JSON")"

[[ "$DOCKER_OK" == "true" ]] || fail "Check 1: expected dockerAvailable=true, got $DOCKER_OK"
[[ "$STORE_ID" == "kidea-official" ]] || fail "Check 1: expected store.id=kidea-official, got $STORE_ID"
[[ "$GOT_APPDATA" == "$APPDATA_ROOT" ]] || fail "Check 1: expected appDataDir=$APPDATA_ROOT, got $GOT_APPDATA"
HAS_LEAK="$(JSON_INPUT="$APPS_JSON" python3 - <<'PY'
import json, os
d = json.loads(os.environ["JSON_INPUT"])
for a in d.get("apps", []):
    a.pop("composeYaml", None)
s = json.dumps(d).lower()
print("true" if ("casa" + "os" in s or "bigbear" in s) else "false")
PY
)"
if [[ "$HAS_LEAK" != "false" ]]; then
  fail "Check 1: unexpected third-party store reference detected in /api/apps"
fi
pass "Check 1: GET /api/apps reported dockerAvailable=true, store=kidea-official, appDataDir=$GOT_APPDATA"

# ---------------------------------------------------------------------------
# Check 2: One-Click Install + Real-Time SSE Progress + docker ps + .env check
# ---------------------------------------------------------------------------
log "Triggering one-click install for '$APP_ID' (real docker compose pull + up -d)..."
INSTALL_RES="$(curl -fsS -b "$COOKIE_JAR" -X POST "$BASE_URL/api/appstore/install" \
  -H 'Content-Type: application/json' \
  -d "{\"id\":\"$APP_ID\",\"autoResolvePorts\":true}")"
JOB_ID="$(json_eval 'd.get("jobId")' "$INSTALL_RES")"
RESOLVED_PORT="$(json_eval 'd.get("resolvedPort")' "$INSTALL_RES")"
[[ -n "$JOB_ID" ]] || fail "Check 2: missing jobId in install response: $INSTALL_RES"

SSE_LOG="$TMP_DATA/install-sse.log"
CREATED_APP_DATA="$APPDATA_ROOT/$APP_ID"
curl -fsS -N --no-buffer --max-time 1800 -b "$COOKIE_JAR" "$BASE_URL/api/appstore/jobs/$JOB_ID/stream" | tee "$SSE_LOG"

grep -q '"status":"done"' "$SSE_LOG" || { cat "$SSE_LOG" >&2; fail "Check 2: install SSE did not reach status=done"; }
grep -q '"phase":"pull"' "$SSE_LOG" || fail "Check 2: install SSE missing pull phase"
grep -q '"phase":"up"' "$SSE_LOG" || fail "Check 2: install SSE missing up phase"

DOCKER_STATUS="$(docker ps --filter "label=com.docker.compose.project=$APP_ID" --format '{{.Names}} {{.Status}}')"
[[ "$DOCKER_STATUS" == *"Up"* ]] || fail "Check 2: container not Up in docker ps: $DOCKER_STATUS"
[[ -d "$APPDATA_ROOT/$APP_ID" ]] || fail "Check 2: AppData directory missing at $APPDATA_ROOT/$APP_ID"
ENV_FILE="$TMP_DATA/apps/$APP_ID/.env"
[[ -f "$ENV_FILE" ]] || fail "Check 2: stack .env file missing at $ENV_FILE"
grep -q '^PUID=' "$ENV_FILE" && grep -q '^PGID=' "$ENV_FILE" && grep -q '^TZ=' "$ENV_FILE" && grep -q '^APP_DATA_DIR=' "$ENV_FILE" \
  || fail "Check 2: missing PUID/PGID/TZ/APP_DATA_DIR in $ENV_FILE"
pass "Check 2: One-Click Install + SSE (pull -> up -> done), docker ps Up ($DOCKER_STATUS), AppData & .env verified"

# ---------------------------------------------------------------------------
# Check 3: Live Container Logs SSE
# ---------------------------------------------------------------------------
LOGS_SSE="$TMP_DATA/logs-sse.txt"
curl -sS -i -N --max-time 6 -b "$COOKIE_JAR" "$BASE_URL/api/apps/logs/stream?id=$APP_ID" > "$LOGS_SSE" || true
grep -qi '^HTTP/.* 200' "$LOGS_SSE" || fail "Check 3: /api/apps/logs/stream did not return HTTP 200"
grep -qi '^Content-Type: text/event-stream' "$LOGS_SSE" || fail "Check 3: missing text/event-stream header"
grep -q '^event: log' "$LOGS_SSE" || fail "Check 3: did not receive any 'event: log' frame from running container"
pass "Check 3: Live container logs streamed over SSE (/api/apps/logs/stream)"

# ---------------------------------------------------------------------------
# Check 4: Real Host Port Conflict Preflight Detection
# ---------------------------------------------------------------------------
PROBE_YAML=$(cat <<EOF
services:
  probe:
    image: nginx:alpine
    ports:
      - "$RESOLVED_PORT:80/tcp"
      - "8088:8088/tcp"
EOF
)
PREFLIGHT_PAYLOAD="$(python3 -c 'import json,sys; print(json.dumps({"id":"port-probe","composeYaml":sys.argv[1]}))' "$PROBE_YAML")"
PRE_RES="$(curl -fsS -b "$COOKIE_JAR" -X POST "$BASE_URL/api/appstore/preflight" \
  -H 'Content-Type: application/json' \
  -d "$PREFLIGHT_PAYLOAD")"
CONFLICTS_OK="$(json_eval 'len([c for c in d.get("conflicts", []) if c.get("suggestedPort", 0) > 0]) >= 2' "$PRE_RES")"
[[ "$CONFLICTS_OK" == "true" ]] || fail "Check 4: expected >=2 detected port conflicts with valid suggestedPort, got: $PRE_RES"
pass "Check 4: Port conflict preflight detected busy ports ($RESOLVED_PORT & 8088) and suggested free ports"

# ---------------------------------------------------------------------------
# Check 5: Safe-by-Default Uninstall (deleteData: false keeps marker file)
# ---------------------------------------------------------------------------
MARKER_FILE="$APPDATA_ROOT/$APP_ID/e2e-keep-marker.txt"
printf 'preserve-during-uninstall\n' > "$MARKER_FILE"

UNINST_RES="$(curl -fsS -b "$COOKIE_JAR" -X POST "$BASE_URL/api/appstore/uninstall" \
  -H 'Content-Type: application/json' \
  -d "{\"id\":\"$APP_ID\",\"deleteData\":false}")"
UNINST_JOB="$(json_eval 'd.get("jobId")' "$UNINST_RES")"
curl -fsS -N --no-buffer -b "$COOKIE_JAR" "$BASE_URL/api/appstore/jobs/$UNINST_JOB/stream" >/dev/null

REM_CONTAINERS="$(docker ps -a --filter "label=com.docker.compose.project=$APP_ID" -q)"
[[ -z "$REM_CONTAINERS" ]] || fail "Check 5: container still present after uninstall: $REM_CONTAINERS"
[[ -f "$MARKER_FILE" ]] || fail "Check 5: marker file was deleted despite deleteData=false!"
grep -q 'preserve-during-uninstall' "$MARKER_FILE" || fail "Check 5: marker file contents corrupted"
pass "Check 5: Safe uninstall (deleteData=false) removed Docker container while preserving AppData marker file"

log "ALL 5 REAL DOCKER E2E CHECKS PASSED!"
