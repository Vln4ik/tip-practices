"""Compare database reads for one product, directly and through the running cache."""
import json
import os
import subprocess
import uuid
from urllib.error import HTTPError
from urllib.parse import urlencode
from urllib.request import urlopen


def read_product(cached):
    # Distinct comments also let the experiment be audited in PostgreSQL's log.
    query = (
        "SELECT title FROM pz7_products WHERE id = 7 /* pz7_cached */"
        if cached else
        "SELECT title FROM pz7_products WHERE id = 7 /* pz7_direct */"
    )
    value = subprocess.check_output(
        ["psql", "-X", "-qAt", "-v", "ON_ERROR_STOP=1", "-c", query],
        text=True, timeout=5,
    ).removesuffix("\n")
    if not value:
        raise RuntimeError("load examples/catalog.sql into the study database first")
    return value


def request(base, route, **params):
    url = base.rstrip("/") + route + "?" + urlencode(params)
    with urlopen(url, timeout=4) as response:
        return response.read().decode("utf-8").removesuffix("\n")


def main():
    base = os.environ.get("PZ7_API", "http://127.0.0.1:8080")
    key = "pz7-demo:" + uuid.uuid4().hex
    direct = [read_product(cached=False) for _ in range(5)]
    cached = []
    trace = []
    for _ in range(5):
        try:
            body = request(base, "/get", key=key)
            prefix = f"VALUE: {key}="
            if not body.startswith(prefix):
                raise ValueError("unexpected /get response")
            value = body[len(prefix):]
            trace.append("hit")
        except HTTPError as exc:
            exc.close()
            if exc.code != 404:
                raise
            value = read_product(cached=True)
            reply = request(base, "/set", key=key, value=value)
            if reply != f"OK: {key}={value} (TTL 10s)":
                raise ValueError("unexpected /set response")
            trace.append("miss")
        cached.append(value)
    if direct != cached:
        raise RuntimeError("source data changed during the comparison")
    print(json.dumps({
        "direct_reads": len(direct), "cached_reads": trace.count("miss"),
        "hits": trace.count("hit"), "trace": trace, "values": cached, "key": key,
    }, ensure_ascii=False, indent=2))


if __name__ == "__main__":
    main()
