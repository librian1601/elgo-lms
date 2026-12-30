#!/bin/sh
#
# Runs the public server of the demo while its data is complete, and stops it
# while reset-demo.sh replaces the data. The two share DEMO_STATE_DIR:
#   ready    the data is complete (made and removed by reset-demo.sh)
#   running  the server is running (made and removed here)
set -eu

state="${DEMO_STATE_DIR:?DEMO_STATE_DIR is required}"
pid=""

stop_server() {
  if [ -n "$pid" ]; then
    kill "$pid" 2>/dev/null || true
    wait "$pid" || true
    pid=""
  fi
  rm -f "$state/running"
}
trap 'stop_server; exit 0' TERM INT

mkdir -p "$state"
rm -f "$state/running"
while :; do
  if [ -e "$state/ready" ]; then
    if [ -z "$pid" ]; then
      touch "$state/running"
      elgo-lms &
      pid=$!
    elif ! kill -0 "$pid" 2>/dev/null; then
      echo "run-app: the server ended by itself" >&2
      stop_server
      exit 1
    fi
  elif [ -n "$pid" ]; then
    echo "run-app: closed for the reset"
    stop_server
  fi
  sleep 1
done
