"""Benchmark the same resources on one private, seeded PostgreSQL database."""

import contextlib
import csv
import io
import json
import math
import os
from pathlib import Path
import socket
import statistics
import subprocess
import tempfile
import time
import urllib.error
import urllib.parse
import urllib.request
import uuid

ROOT = Path(__file__).resolve().parents[1]
OUT = Path(os.environ.get("RESULTS", ROOT / "results")).resolve()
OUT.mkdir(parents=True, exist_ok=True)
TAG = "pz14-" + uuid.uuid4().hex[:10]


def port():
    with socket.socket() as s:
        s.bind(("127.0.0.1", 0))
        return s.getsockname()[1]


def cmd(args, env, stdin_text=None, timeout=150):
    r = subprocess.run(
        args,
        cwd=ROOT,
        env=env,
        input=stdin_text,
        text=True,
        capture_output=True,
        timeout=timeout,
    )
    if r.returncode:
        raise RuntimeError((args[:5], r.stderr[-800:], r.stdout[-400:]))
    return r.stdout


def save(name, obj):
    (OUT / name).write_text(json.dumps(obj, indent=2, ensure_ascii=False) + "\n")


def http(base, path, method="GET", payload=None):
    body = json.dumps(payload).encode() if payload is not None else None
    q = urllib.request.Request(
        base + path,
        data=body,
        method=method,
        headers={"Content-Type": "application/json"},
    )
    try:
        r = urllib.request.urlopen(q, timeout=8)
    except urllib.error.HTTPError as e:
        r = e
    with r:
        raw = r.read()
        return r.status, dict(r.headers.items()), json.loads(raw) if raw else None


@contextlib.contextmanager
def server(binary, env, mode, limit, pg, redis):
    hp = port()
    base = f"http://127.0.0.1:{hp}"
    origin = f"postgres://course:local-demo@127.0.0.1:{pg}/notes?sslmode=disable"
    args = dict(
        env,
        APP_ADDR=f"127.0.0.1:{hp}",
        MODE=mode,
        POOL_MAX=str(limit),
        READ_DSN=origin
        + "&default_transaction_read_only=on&application_name=pz14_read",
        WRITE_DSN=origin + "&application_name=pz14_write",
        REDIS_ADDR=f"127.0.0.1:{redis}",
        CACHE_PREFIX=TAG,
    )
    with (OUT / (mode + "-" + str(limit) + ".server.log")).open("w") as logs:
        p = subprocess.Popen([binary], cwd=ROOT, env=args, stdout=logs, stderr=logs)
        try:
            deadline = time.monotonic() + 12
            while time.monotonic() < deadline and p.poll() is None:
                try:
                    if http(base, "/health")[0] == 200:
                        break
                except OSError:
                    pass
                time.sleep(0.05)
            else:
                raise RuntimeError("application did not start")
            yield base
        finally:
            p.terminate()
            p.wait(timeout=8)


def sample(base, path, label, env):
    request_count = 240
    clients = 8
    output = cmd(
        ["hey", "-n", str(request_count), "-c", str(clients), "-o", "csv", base + path],
        env,
    )
    (OUT / (label + ".csv")).write_text(output)
    rows = list(csv.DictReader(io.StringIO(output)))
    if len(rows) != request_count:
        raise ValueError(f"{label}: expected {request_count} samples, got {len(rows)}")

    def column(prefix):
        return next(key for key in rows[0] if key.strip().lower().startswith(prefix))

    duration_column = column("response-time")
    start_column = column("offset")
    status_column = column("status-code")
    durations = [float(row[duration_column]) for row in rows]
    starts = [float(row[start_column]) for row in rows]
    elapsed = max(start + duration for start, duration in zip(starts, durations)) - min(
        starts
    )
    latency_ms = sorted(duration * 1000 for duration in durations)
    errors = sum(int(row[status_column]) != 200 for row in rows)
    if errors:
        raise RuntimeError(f"{label}: {errors} HTTP responses differed from 200")
    return {
        "requests": request_count,
        "clients": clients,
        "rps": request_count / elapsed,
        "p95_ms": latency_ms[math.ceil(0.95 * request_count) - 1],
        "p99_ms": latency_ms[math.ceil(0.99 * request_count) - 1],
        "errors": errors,
        "error_rate": errors / request_count,
    }


def workload(base, path, label, env):
    rounds = [sample(base, path, f"{label}-r{number}", env) for number in range(1, 4)]
    requests = sum(row["requests"] for row in rounds)
    errors = sum(row["errors"] for row in rounds)
    return {
        "requests": requests,
        "clients": rounds[0]["clients"],
        "rps": statistics.median(row["rps"] for row in rounds),
        "p95_ms": statistics.median(row["p95_ms"] for row in rounds),
        "p99_ms": statistics.median(row["p99_ms"] for row in rounds),
        "errors": errors,
        "error_rate": errors / requests,
        "rounds": rounds,
    }


def main():
    pg = port()
    redis = port()
    env = dict(
        os.environ,
        PG_PORT=str(pg),
        CACHE_PORT=str(redis),
        COMPOSE_PROJECT_NAME=TAG,
        GOWORK="off",
    )
    compose = ["docker", "compose"]
    sqlcmd = compose + [
        "exec",
        "-T",
        "db",
        "psql",
        "-X",
        "-qAt",
        "-v",
        "ON_ERROR_STOP=1",
        "-U",
        "course",
        "-d",
        "notes",
    ]

    def sql(s):
        return cmd(sqlcmd, env, stdin_text=s + "\n").strip()

    def stats():
        return json.loads(
            sql(
                """SELECT coalesce(json_agg(row_to_json(x)),'[]'::json) FROM
          (SELECT query,calls,rows,round(total_exec_time::numeric,3) AS total_ms,
           round(mean_exec_time::numeric,4) AS mean_ms,shared_blks_hit,shared_blks_read
           FROM pg_stat_statements WHERE dbid=(SELECT oid FROM pg_database WHERE datname=current_database())
           AND query NOT ILIKE '%pg_stat_statements%' AND query NOT ILIKE '%pg_stat_activity%'
           ORDER BY total_exec_time DESC LIMIT 15) x;"""
            )
        )

    def explain(name, q):
        (OUT / (name + ".plan.txt")).write_text(
            sql("EXPLAIN (ANALYZE, BUFFERS) " + q) + "\n"
        )
        return json.loads(sql("EXPLAIN (ANALYZE, BUFFERS, FORMAT JSON) " + q))[0]

    assert not cmd(
        ["docker", "ps", "-aq", "--filter", "label=com.docker.compose.project=" + TAG],
        env,
    ).strip()
    report = {"workload": {}, "pools": [], "statements": {}, "plans": {}}
    with tempfile.TemporaryDirectory() as tmp:
        binary = Path(tmp) / "api"
        cmd(["go", "build", "-trimpath", "-o", str(binary), "./cmd/api"], env)
        try:
            cmd(compose + ["up", "-d", "--wait"], env)
            sql((ROOT / "sql/schema.sql").read_text())
            sql((ROOT / "sql/seed.sql").read_text())
            assert sql("SELECT count(*) FROM notes;") == "60000"
            report["go"] = cmd(["go", "version"], env).strip()
            report["driver"] = cmd(["go", "list", "-m", "github.com/jackc/pgx/v5"], env).strip()
            report["postgres"] = sql("SHOW server_version;")
            report["redis"] = cmd(
                compose + ["exec", "-T", "cache", "redis-server", "--version"], env
            ).strip()
            boundary = json.loads(
                sql(
                    "SELECT row_to_json(v) FROM (SELECT id,to_char(created_at AT TIME ZONE 'UTC','YYYY-MM-DD\"T\"HH24:MI:SS.US\"Z\"') AS stamp FROM notes ORDER BY created_at DESC,id DESC OFFSET 44999 LIMIT 1)v;"
                )
            )
            seek = urllib.parse.quote(
                boundary["stamp"] + "," + str(boundary["id"]), safe=""
            )
            baseline = "/notes?limit=20&offset=45000"
            optimized = "/notes?limit=20&after=" + seek
            match = "/notes?q=redis&limit=20"
            byid = "/notes/777"
            batch = "/notes/batch?ids=" + ",".join(str(i) for i in range(1, 21))
            query = "SELECT id,title,created_at FROM notes ORDER BY created_at DESC,id DESC OFFSET 45000 LIMIT 20;"
            keyset = f"SELECT id,title,created_at FROM notes WHERE (created_at,id)<('{boundary['stamp']}'::timestamptz,{int(boundary['id'])}) ORDER BY created_at DESC,id DESC LIMIT 20;"
            search = "SELECT id,title FROM notes WHERE to_tsvector('simple',title) @@ plainto_tsquery('simple','redis');"
            baseline_rows = None
            for mode, route in [("baseline", baseline), ("optimized", optimized)]:
                if mode == "optimized":
                    sql((ROOT / "sql/indexes.sql").read_text())
                    sql("VACUUM (ANALYZE) notes;")
                report["plans"][mode] = {
                    "list": explain(
                        mode + "-list", query if mode == "baseline" else keyset
                    ),
                    "search": explain(mode + "-search", search),
                }
                if mode == "optimized":
                    report["plans"][mode]["indexed_offset"] = explain(
                        "indexed-offset", query
                    )
                with server(binary, env, mode, 8, pg, redis) as url:
                    st, _, rows = http(url, route)
                    assert st == 200 and len(rows) == 20
                    if baseline_rows is None:
                        baseline_rows = rows
                    else:
                        assert rows == baseline_rows
                    assert http(url, match)[0] == 200
                    assert [n["id"] for n in http(url, batch)[2]] == list(range(1, 21))
                    for name, path in [("list", route), ("id", byid), ("batch", batch)]:
                        http(url, path)
                        sql("SELECT pg_stat_statements_reset();")
                        report["workload"][mode + "-" + name] = workload(
                            url, path, mode + "-" + name, env
                        )
                        report["statements"][mode + "-" + name] = stats()
                    if mode == "optimized":
                        code, _, created = http(
                            url,
                            "/notes",
                            "POST",
                            {"title": "Проверка транзакции", "content": "first"},
                        )
                        assert code == 201
                        id = created["id"]
                        path = "/notes/" + str(id)

                        def get():
                            return http(url, path)

                        s, h, a = get()
                        assert s == 200 and h["X-Cache"] == "miss"
                        assert get()[1]["X-Cache"] == "hit"
                        ttl = int(
                            cmd(
                                compose
                                + [
                                    "exec",
                                    "-T",
                                    "cache",
                                    "redis-cli",
                                    "TTL",
                                    TAG + ":" + str(id),
                                ],
                                env,
                            )
                        )
                        assert 0 < ttl <= 45
                        assert http(url, path, "PATCH", {"content": "second"})[0] == 200
                        s, h, a = get()
                        assert (
                            s == 200
                            and h["X-Cache"] == "miss"
                            and a["content"] == "second"
                        )
                        assert get()[1]["X-Cache"] == "hit"
                        assert http(url, path, "DELETE")[0] == 204 and get()[0] == 404
                        events = sql(
                            f"SELECT string_agg(operation,',' ORDER BY id) FROM note_events WHERE note_id={int(id)};"
                        )
                        assert events == "create,patch,delete"
                        report["cache"] = {
                            "ttl_observed": ttl,
                            "after_patch": "second",
                            "read_after_delete": 404,
                            "events": events,
                        }
                        # The constraint is local to this disposable benchmark database.
                        sql(
                            "ALTER TABLE note_events ADD CONSTRAINT reject_create_probe CHECK (operation <> 'create') NOT VALID;"
                        )
                        assert (
                            http(
                                url,
                                "/notes",
                                "POST",
                                {"title": "Rollback probe", "content": "temp"},
                            )[0]
                            == 500
                        )
                        assert (
                            sql(
                                "SELECT count(*) FROM notes WHERE title='Rollback probe';"
                            )
                            == "0"
                        )
                        sql(
                            "ALTER TABLE note_events DROP CONSTRAINT reject_create_probe;"
                        )
                        report["rollback"] = True
            for limit in [2, 4, 8, 16]:
                with server(binary, env, "optimized", limit, pg, redis) as url:
                    http(url, optimized)
                    metrics = workload(url, optimized, "pool-" + str(limit), env)
                    s = http(url, "/pool")[2]
                    report["pools"].append(
                        dict(
                            open=limit,
                            wait=s["read"]["WaitCount"],
                            write_limit=s["write"]["MaxOpenConnections"],
                            **metrics,
                        )
                    )
            report["equivalent_page_ids"] = [n["id"] for n in baseline_rows]
            save("measurement.json", report)
            print(json.dumps(report["workload"]))
        finally:
            cmd(compose + ["down", "--volumes"], env)


if __name__ == "__main__":
    main()
