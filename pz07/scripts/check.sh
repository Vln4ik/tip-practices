#!/usr/bin/env bash
# Run the full Go suite against a private, temporary Redis instance.
set -euo pipefail
cd "$(dirname "$0")/.."
command -v redis-server >/dev/null
command -v redis-cli >/dev/null
umask 077
scratch=$(mktemp -d /tmp/pz7-check.XXXXXXXX)
pid=""
cleanup() {
  if [[ -n "$pid" ]]; then
    kill "$pid" 2>/dev/null || true
    wait "$pid" 2>/dev/null || true
  fi
  rm -rf -- "$scratch"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
unset REDISCLI_AUTH REDIS_TEST_PASSWORD
export REDIS_TEST_ADDR="$scratch/redis.sock" GOWORK=off
redis-server --port 0 --unixsocket "$REDIS_TEST_ADDR" --unixsocketperm 700 \
  --dir "$scratch" --save "" --appendonly no --daemonize no >"$scratch/redis.log" 2>&1 &
pid=$!
for ((i=0; i<120; i++)); do
  if [[ "$(redis-cli -s "$REDIS_TEST_ADDR" --raw PING 2>/dev/null || true)" == "PONG" ]]; then
    go test -race -count=1 -v ./...
    exit 0
  fi
  if ! kill -0 "$pid" 2>/dev/null; then break; fi
  sleep 0.05
done
cat "$scratch/redis.log" >&2
exit 1
