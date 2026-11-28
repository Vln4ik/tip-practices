#!/usr/bin/env bash
# Run the integration tests on a private PostgreSQL cluster.
set -euo pipefail
cd "$(dirname "$0")/.."
pgbin="${PGBIN:-$(pg_config --bindir)}"
if [[ ! -x "$pgbin/initdb" || ! -x "$pgbin/pg_ctl" ]]; then
  echo "Set PGBIN to the bin directory of PostgreSQL 14 or newer." >&2
  exit 1
fi
scratch=$(mktemp -d /tmp/pz6-check.XXXXXXXX)
cleanup() {
  if [[ -f "$scratch/data/postmaster.pid" ]]; then
    if ! "$pgbin/pg_ctl" -D "$scratch/data" -m fast -w stop >/dev/null; then
      echo "Unable to stop test cluster in $scratch" >&2
      return 1
    fi
  fi
  rm -rf -- "$scratch"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
umask 077
mkdir "$scratch/socket"
export PGHOST="$scratch/socket" PGUSER=postgres PGPORT=5432 PGDATABASE=pz6_gorm
unset PGSERVICE PGOPTIONS PGPASSWORD PGHOSTADDR
: > "$scratch/pgpass"
export PGPASSFILE="$scratch/pgpass" PSQLRC=/dev/null PGCLIENTENCODING=UTF8 PGOPTIONS='-c timezone=UTC'
"$pgbin/initdb" -D "$scratch/data" -U postgres --encoding=UTF8 --locale=C --auth-local=trust --auth-host=reject >/dev/null
"$pgbin/pg_ctl" -D "$scratch/data" -l "$scratch/server.log" -o "-c listen_addresses='' -k $PGHOST -p $PGPORT" -w start >/dev/null
sql=("$pgbin/psql" -X -v ON_ERROR_STOP=1 -P pager=off)
"${sql[@]}" -d postgres -c 'CREATE DATABASE pz6_gorm'
export PZ6_TEST_DSN="host=$PGHOST port=$PGPORT user=postgres dbname=pz6_gorm sslmode=disable"
export GOWORK=off
go test -race -count=1 -v ./...
