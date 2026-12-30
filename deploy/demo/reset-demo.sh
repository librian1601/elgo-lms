#!/usr/bin/env bash
#
# Resets the public demo of elgo-lms: deletes its database, uploads and sessions,
# applies the migrations, and fills in sample data (seed-demo.mjs).
#
#   reset-demo.sh          reset once, for example from cron
#   reset-demo.sh --loop   reset now and then every DEMO_RESET_INTERVAL seconds
#
# THIS DELETES EVERYTHING IN THE DATABASE IT IS POINTED AT. It only runs if
#   - ELGO_DEMO_RESET_CONFIRM is exactly "yes",
#   - the name of the database ends in "_demo",
#   - no elgo.yaml of a normal installation is in sight, and
#   - the upload directory and the Redis database were empty when this script first
#     used them, which it notes in the file <STORAGE_LOCAL_DIR>.demo.
#
# docker-compose.demo.yml runs it in a container of its own. While the data is
# replaced, run-app.sh keeps the public server stopped.
#
# Environment:
#   ELGO_DEMO_RESET_CONFIRM  yes
#   DATABASE_URL             database to reset; its role may create databases
#   REDIS_ADDR, REDIS_DB     Redis database to clear (default 127.0.0.1:6379, 0)
#   STORAGE_LOCAL_DIR        absolute path of the uploads
#   DEMO_APP_URL             public address, such as https://demo.example.edu
#   DEMO_RESET_INTERVAL      seconds between two resets (default 21600: 6 hours)
#   DEMO_STATE_DIR           shared with run-app.sh; leave it out without it
#   ELGO_BIN                 program to use (default: elgo-lms)
#   DEMO_SEED_PORT           local port used while seeding (default 18080)

set -euo pipefail

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
program="${ELGO_BIN:-elgo-lms}"
redis_addr="${REDIS_ADDR:-127.0.0.1:6379}"
redis_db="${REDIS_DB:-0}"
port="${DEMO_SEED_PORT:-18080}"
interval="${DEMO_RESET_INTERVAL:-21600}"
state="${DEMO_STATE_DIR:-}"

work=""
server=""

say() { printf '%s %s\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$*"; }
die() {
  printf 'reset-demo: %s\n' "$*" >&2
  exit 1
}

# ---- guards ----

# database_name prints the name in a postgres:// address.
database_name() {
  local rest="${DATABASE_URL#*://}"
  rest="${rest#*/}"
  printf '%s' "${rest%%\?*}"
}

# maintenance_url is the same server with the database "postgres", from which the
# demo database can be dropped.
maintenance_url() {
  local query=""
  case "$DATABASE_URL" in *\?*) query="?${DATABASE_URL#*\?}" ;; esac
  local base="${DATABASE_URL%%\?*}"
  printf '%s/postgres%s' "${base%/*}" "$query"
}

check_environment() {
  [ "${ELGO_DEMO_RESET_CONFIRM:-}" = yes ] ||
    die "this deletes all data of the database. Set ELGO_DEMO_RESET_CONFIRM=yes for a demo, and never anywhere else"
  [[ "${DATABASE_URL:-}" =~ ^postgres(ql)?://[^/]+/[a-z][a-z0-9_]*_demo(\?.*)?$ ]] ||
    die "DATABASE_URL must be a postgres:// address of a database whose name ends in _demo"
  [[ "${STORAGE_LOCAL_DIR:-}" =~ ^/[^/]+/.+ ]] || die "STORAGE_LOCAL_DIR must be the absolute path of the demo uploads"
  case "/$STORAGE_LOCAL_DIR/" in */../* | */./*) die "STORAGE_LOCAL_DIR must not contain . or .." ;; esac
  [ -n "${DEMO_APP_URL:-}" ] || die "DEMO_APP_URL is required"
  [[ "$redis_addr" =~ ^[^:]+:[0-9]+$ ]] || die "REDIS_ADDR must be host:port"
  [[ "$redis_db" =~ ^[0-9]+$ ]] || die "REDIS_DB must be a number"
  [[ "$interval" =~ ^[0-9]+$ ]] && [ "$interval" -ge 600 ] || die "DEMO_RESET_INTERVAL must be at least 600 seconds"
  local config
  for config in "${ELGO_CONFIG_PATH:-}" /var/lib/elgo-lms/elgo.yaml "$(dirname "$STORAGE_LOCAL_DIR")/../elgo.yaml"; do
    if [ -n "$config" ] && [ -e "$config" ]; then die "$config belongs to a normal installation; refusing to touch it"; fi
  done
  local tool
  for tool in "$program" psql node; do
    command -v "$tool" >/dev/null 2>&1 || die "$tool is required"
  done
  if [ -d "$STORAGE_LOCAL_DIR" ] && [ ! -e "$STORAGE_LOCAL_DIR.demo" ] && [ -n "$(ls -A "$STORAGE_LOCAL_DIR")" ]; then
    die "$STORAGE_LOCAL_DIR holds files that this script did not create"
  fi
}

# redis_command sends one command per argument and prints the answers.
redis_command() {
  local command
  exec 3<>"/dev/tcp/${redis_addr%:*}/${redis_addr##*:}" || return 1
  printf 'SELECT %s\r\n' "$redis_db" >&3
  for command in "$@"; do printf '%s\r\n' "$command" >&3; done
  printf 'QUIT\r\n' >&3
  tr -d '\r' <&3
  exec 3>&-
}

check_redis() {
  local answer
  answer="$(redis_command DBSIZE)" || die "Redis at $redis_addr does not answer"
  # +OK for SELECT, the number of keys, +OK for QUIT.
  [[ "$answer" =~ ^\+OK$'\n':([0-9]+)$'\n' ]] || die "Redis at $redis_addr refused: ${answer//$'\n'/ }"
  if [ "${BASH_REMATCH[1]}" != 0 ] && ! grep -qxF "redis $redis_addr/$redis_db" "$STORAGE_LOCAL_DIR.demo" 2>/dev/null; then
    die "Redis database $redis_db at $redis_addr holds keys that this script did not create"
  fi
}

# ---- reset ----

stop_seeding() {
  if [ -n "$server" ]; then
    kill "$server" 2>/dev/null || true
    wait "$server" 2>/dev/null || true
    server=""
  fi
}

cleanup() {
  stop_seeding
  if [ -n "$work" ]; then rm -rf "$work"; fi
  work=""
}
trap cleanup EXIT
trap 'exit 143' TERM
trap 'exit 130' INT

# close_portal asks run-app.sh to stop the public server and waits for it.
close_portal() {
  [ -n "$state" ] || return 0
  mkdir -p "$state"
  rm -f "$state/ready"
  local tries=40
  while [ -e "$state/running" ] && [ "$tries" -gt 0 ]; do
    tries=$((tries - 1))
    sleep 1
  done
  # Left behind by a container that was killed.
  rm -f "$state/running"
}

open_portal() {
  if [ -n "$state" ]; then touch "$state/ready"; fi
}

reset_data() {
  local name
  name="$(database_name)"
  say "deleting the database $name, the uploads and the sessions"
  # The name was checked against [a-z0-9_] above.
  psql --no-psqlrc --quiet --set=ON_ERROR_STOP=1 --dbname="$(maintenance_url)" \
    --command="DROP DATABASE IF EXISTS $name WITH (FORCE)" \
    --command="CREATE DATABASE $name ENCODING 'UTF8' TEMPLATE template0"
  mkdir -p "$STORAGE_LOCAL_DIR"
  printf 'Deleted regularly by reset-demo.sh.\nredis %s/%s\n' "$redis_addr" "$redis_db" >"$STORAGE_LOCAL_DIR.demo"
  find "$STORAGE_LOCAL_DIR" -mindepth 1 -delete
  redis_command FLUSHDB >/dev/null
}

# seed starts the program in Setup Mode on a local port, with a configuration
# that is thrown away, and lets seed-demo.mjs use its API.
seed() {
  local token tries=60
  token="$(node -e 'console.log(require("node:crypto").randomBytes(24).toString("hex"))')"
  env -u JWT_SECRET -u REDIS_URL -u APP_URL -u FRONTEND_ORIGIN \
    APP_ENV=production APP_PORT="$port" ELGO_CONFIG_PATH="$work/elgo.yaml" ELGO_SETUP_TOKEN="$token" \
    REDIS_ADDR="$redis_addr" REDIS_DB="$redis_db" \
    RATE_LIMIT_LOGIN_PER_MINUTE=0 RATE_LIMIT_ENROL_PER_MINUTE=0 \
    "$program" --data-dir "$work" >"$work/server.log" 2>&1 &
  server=$!
  until node -e 'fetch(process.argv[1]).then((r) => process.exit(r.ok ? 0 : 1), () => process.exit(1))' "http://127.0.0.1:$port/healthz"; do
    tries=$((tries - 1))
    if [ "$tries" -le 0 ] || ! kill -0 "$server" 2>/dev/null; then
      tail -n 30 "$work/server.log" >&2
      die "the server for the sample data did not start"
    fi
    sleep 0.5
  done
  if ! DEMO_BASE_URL="http://127.0.0.1:$port" DEMO_SETUP_TOKEN="$token" DEMO_STORAGE_DIR="$STORAGE_LOCAL_DIR" \
    node "$here/seed-demo.mjs"; then
    tail -n 30 "$work/server.log" >&2
    die "the sample data could not be created; the demo stays closed"
  fi
  stop_seeding
  # Sessions and caches of the seeding server, which had other keys.
  redis_command FLUSHDB >/dev/null
}

reset_demo() {
  check_environment
  check_redis
  close_portal
  work="$(mktemp -d)"
  reset_data
  say "applying the migrations"
  (cd "$work" && ELGO_CONFIG_PATH="$work/none.yaml" "$program" migrate up)
  seed
  cleanup
  open_portal
  say "the demo is ready"
}

case "${1:-}" in
  '') reset_demo ;;
  --loop)
    while :; do
      # A failure ends the script; the container starts it again.
      reset_demo
      say "next reset in $interval seconds"
      sleep "$interval" &
      wait $!
    done
    ;;
  *) die "usage: reset-demo.sh [--loop]" ;;
esac
