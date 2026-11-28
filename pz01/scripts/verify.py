"""Build and exercise the HTTP service. Requires Go, Git, Python 3.9+ and curl."""

import argparse
import hashlib
import json
import os
from pathlib import Path
import platform
import shutil
import signal
import socket
import subprocess
import time
import uuid
from datetime import datetime, timezone


ROOT = Path(__file__).resolve().parents[1]
ENV = {**os.environ, "GOWORK": "off", "CGO_ENABLED": "0"}
CURL = "curl.exe" if os.name == "nt" else "curl"


def check(condition, message):
    if not condition:
        raise RuntimeError(message)


def run(*args):
    return subprocess.check_output(args, cwd=ROOT, env=ENV, text=True, timeout=180)


def stop(server):
    if server.poll() is not None:
        return
    # go run starts a child executable. Stop only this verification's process tree.
    if os.name == "nt":
        subprocess.run(["taskkill", "/PID", str(server.pid), "/T", "/F"],
                       stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, check=False)
    else:
        os.killpg(server.pid, signal.SIGTERM)
    server.wait(timeout=10)


def request(port, method, path):
    url = f"http://127.0.0.1:{port}{path}"
    args = [CURL, "--noproxy", "*", "-siS", "--max-time", "5", "-X", method, url]
    raw = run(*args)
    headers, body = raw.split("\n\n", 1)
    status_line, *rest = headers.splitlines()
    content_type = next(line.split(":", 1)[1].strip() for line in rest
                        if line.lower().startswith("content-type:"))
    return {"method": method, "path": path, "url": url, "raw": raw,
            "status": int(status_line.split()[1]), "content_type": content_type, "body": body}


def verify_process(label, command, out):
    with socket.socket() as reservation:
        reservation.bind(("127.0.0.1", 0))
        port = reservation.getsockname()[1]
    log_path = out / (label + ".log")
    options = {"start_new_session": True} if os.name != "nt" else {}
    with log_path.open("wb") as log:
        proc = subprocess.Popen(command, cwd=ROOT, env={**ENV, "APP_PORT": str(port)},
                                stdout=log, stderr=log, **options)
        try:
            deadline = time.monotonic() + 75
            while time.monotonic() < deadline:
                check(proc.poll() is None, f"{label} exited before listening; see {log_path}")
                try:
                    with socket.create_connection(("127.0.0.1", port), timeout=0.25):
                        break
                except OSError:
                    time.sleep(0.12)
            else:
                raise TimeoutError(f"{label} did not listen; see {log_path}")
            samples = [request(port, "GET", "/hello"), request(port, "GET", "/user"),
                       request(port, "GET", "/user")]
            start = datetime.now(timezone.utc).replace(microsecond=0)
            samples.append(request(port, "GET", "/health"))
            end = datetime.now(timezone.utc)
            samples.extend([request(port, "GET", "/missing"), request(port, "POST", "/hello")])
        finally:
            stop(proc)

    check([r["status"] for r in samples] == [200, 200, 200, 200, 404, 405], "unexpected status")
    hello = samples[0]
    check(hello["content_type"] == "text/plain; charset=utf-8" and
          hello["body"] == "Hello, world!\n", "incorrect greeting")
    identifiers = []
    for sample in samples[1:3]:
        check(sample["content_type"] == "application/json", "incorrect user content type")
        user = json.loads(sample["body"])
        user_id = uuid.UUID(user["id"])
        check(user == {"id": str(user_id), "name": "Gopher"} and
              user_id.version == 4 and user_id.variant == uuid.RFC_4122, "invalid user response")
        identifiers.append(user_id)
    check(identifiers[0] != identifiers[1], "repeated user ID")
    health = json.loads(samples[3]["body"])
    check(samples[3]["content_type"] == "application/json" and health["status"] == "ok",
          "incorrect health response")
    stamp = datetime.strptime(health["time"], "%Y-%m-%dT%H:%M:%SZ").replace(tzinfo=timezone.utc)
    check(start <= stamp <= end, "health timestamp outside request interval")

    log_lines = [line for line in log_path.read_text(encoding="utf-8", errors="replace").splitlines()
                 if "method=" in line]
    check(len(log_lines) == len(samples), "expected one access log entry per request")
    for sample, line in zip(samples, log_lines):
        expected = 'method={} path="{}" status={} duration='.format(
            sample["method"], sample["path"], sample["status"])
        check(expected in line, "incorrect access log entry: " + line)
    return {"mode": label, "app_port": port, "requests": samples, "access_log": log_lines}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--out", type=Path, default=ROOT / "evidence")
    parser.add_argument("--wine-exe", type=Path, help="also check this Windows executable via Wine")
    args = parser.parse_args()
    out = args.out.resolve()
    out.mkdir(parents=True, exist_ok=True)
    binary = out / ("helloapi.exe" if os.name == "nt" else "helloapi")
    env_info = {"system": platform.platform(), "go": run("go", "version").strip(),
                "git": run("git", "--version").strip(),
                "target": run("go", "env", "GOOS", "GOARCH").split()}
    tracked = subprocess.run(["git", "ls-files", "--error-unmatch", "--", "go.mod"],
                             cwd=ROOT, env=ENV, stdout=subprocess.DEVNULL,
                             stderr=subprocess.DEVNULL, check=False)
    commit = run("git", "rev-parse", "HEAD").strip() if tracked.returncode == 0 else None
    print(env_info["go"], env_info["git"], sep="\n", flush=True)
    check(not run("gofmt", "-l", "./cmd").strip(), "source requires gofmt")
    dependency_check = ["go", "mod", "verify"]
    if (ROOT / "vendor" / "modules.txt").is_file():
        dependency_check = ["go", "list", "-mod=vendor", "./..."]
    commands = [["go", "fmt", "./..."], dependency_check, ["go", "vet", "./..."],
                ["go", "test", "-count=1", "./..."],
                ["go", "build", "-trimpath", "-buildvcs=false", "-o", str(binary), "./cmd/server"]]
    transcript = [f"$ go version\n{env_info['go']}", f"$ git --version\n{env_info['git']}",
                  env_info["system"]]
    for cmd in commands:
        text = run(*cmd).strip()
        # Display the portable output filename rather than the machine's temp directory.
        display = [binary.name if arg == str(binary) else arg for arg in cmd]
        transcript.append("$ " + " ".join(display) + "\n" + (text or "(exit 0)"))
    modes = [("source", ["go", "run", "./cmd/server"]), ("binary", [str(binary)])]
    if args.wine_exe:
        check(shutil.which("wine"), "Wine is required for --wine-exe")
        modes.append(("wine", ["wine", str(args.wine_exe.resolve())]))
    sessions = []
    for label, command in modes:
        session = verify_process(label, command, out)
        sessions.append(session)
        print(f"{label}: hello, two unique UUIDv4s, UTC health timestamp, 404/405, access log: PASS",
              flush=True)
        transcript.append(f"\n[{label}] APP_PORT={session['app_port']}")
        for req in session["requests"]:
            transcript.append(f"$ {CURL} -i -X {req['method']} {req['url']}\n{req['raw'].rstrip()}")
        transcript.extend(session["access_log"])
    report = {"result": "PASS", "verified_at_utc": datetime.now(timezone.utc).isoformat(),
              "commit": commit, "environment": env_info, "sessions": sessions,
              "binary_sha256": hashlib.sha256(binary.read_bytes()).hexdigest()}
    if args.wine_exe:
        report["wine_exe_sha256"] = hashlib.sha256(args.wine_exe.read_bytes()).hexdigest()
        report["wine_version"] = run("wine", "--version").strip()
    (out / "verification.json").write_text(json.dumps(report, ensure_ascii=False, indent=2) + "\n",
                                          encoding="utf-8")
    (out / "verification.txt").write_text("\n\n".join(transcript) + "\n", encoding="utf-8")


if __name__ == "__main__":
    main()
