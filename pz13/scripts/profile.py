"""Capture profiles from two local processes under the same bounded workload."""
import concurrent.futures as futures
import http.client
import json
import os
from pathlib import Path
import socket
import statistics
import subprocess as sp
import tempfile
import threading
import time
import urllib.request

ROOT = Path(__file__).resolve().parents[1]
OUT = Path(os.environ.get("RESULTS", ROOT / "results")).resolve()
OUT.mkdir(parents=True, exist_ok=True)
CPU_SECONDS = 30
WORKERS = 8
REQUESTS = 200

def get(port, path, timeout=45):
    with urllib.request.urlopen(f"http://127.0.0.1:{port}{path}", timeout=timeout) as r:
        return r.read()

def available_port():
    with socket.socket() as s:
        s.bind(("127.0.0.1", 0))
        return s.getsockname()[1]

def wait_http(port, path):
    until = time.monotonic() + 25
    while time.monotonic() < until:
        try:
            return get(port, path, 1)
        except OSError:
            time.sleep(.1)
    raise RuntimeError(f"HTTP startup failed on {port}")

def worker(port, count, stop=None):
    latencies = []
    with_http = http.client.HTTPConnection("127.0.0.1", port, timeout=15)
    try:
        while (stop is None and len(latencies) < count) or (stop is not None and not stop.is_set()):
            start = time.perf_counter()
            with_http.request("GET", "/work")
            r = with_http.getresponse()
            assert r.status == 200 and r.read().strip() == b"39088169"
            latencies.append(1000*(time.perf_counter()-start))
    finally:
        with_http.close()
    return latencies

def profile_mode(mode, binary, source_tree):
    port = available_port()
    with (OUT / (mode+".timers.log")).open("w") as log:
        p = sp.Popen([binary], cwd=ROOT, env=dict(os.environ, APP_ADDR=f"127.0.0.1:{port}", FIB_MODE=mode), stderr=log)
        try:
            assert b"profile" in wait_http(port, "/debug/pprof/")
            for _ in range(5):
                assert get(port, "/work?timed=1").strip() == b"39088169"
            with futures.ThreadPoolExecutor(max_workers=WORKERS) as pool:
                start = time.perf_counter()
                jobs = [pool.submit(worker, port, REQUESTS//WORKERS) for _ in range(WORKERS)]
                lat = sorted(x for j in jobs for x in j.result())
                elapsed = time.perf_counter()-start
                stop = threading.Event()
                jobs = [pool.submit(worker, port, 0, stop) for _ in range(WORKERS)]
                try:
                    data = get(port, f"/debug/pprof/profile?seconds={CPU_SECONDS}")
                finally:
                    stop.set()
                samples = sum(len(j.result()) for j in jobs)
                (OUT / (mode+".cpu.pb.gz")).write_bytes(data)
                assert all(x == b"ok\n" for x in pool.map(lambda _:get(port,"/sample/lock"),range(64)))
            assert get(port, "/sample/heap").strip() == b"128"
            for name in ("heap","goroutine","block","mutex"):
                (OUT/(mode+"."+name+".pb.gz")).write_bytes(get(port,"/debug/pprof/"+name+("?gc=1" if name=="heap" else "")))
            for label, options, name in [("cpu-top",["-top"],"cpu"),("cpu-list",["-list=work.Fib"],"cpu"),("callgraph",["-dot"],"cpu"),("inuse",["-top","-inuse_space"],"heap"),("alloc",["-top","-alloc_space"],"heap"),("block",["-top"],"block"),("mutex",["-top"],"mutex"),("goroutine",["-top"],"goroutine")]:
                path=OUT/(mode+"."+label+(".dot" if label=="callgraph" else ".txt"))
                with path.open("w") as fp:
                    cmd=["go","tool","pprof",*options,"-source_path="+str(source_tree),str(binary),str(OUT/(mode+"."+name+".pb.gz"))]
                    result=sp.run(cmd,cwd=ROOT,stdout=fp,stderr=sp.PIPE,text=True)
                    if result.returncode and mode=="fast" and label=="cpu-list" and "no matches" in result.stderr:
                        fp.write(result.stderr)
                    else:
                        result.check_returncode()
            webport=available_port()
            web=sp.Popen(["go","tool","pprof","-http=127.0.0.1:"+str(webport),"-no_browser",str(OUT/(mode+".cpu.pb.gz"))],cwd=ROOT,stdout=sp.DEVNULL,stderr=sp.DEVNULL,start_new_session=True)
            try:
                flame=wait_http(webport,"/ui/flamegraph")
                assert b"Stack" in flame or b"stack" in flame
                (OUT/(mode+".flamegraph.html")).write_bytes(flame)
            finally:
                import signal
                os.killpg(web.pid,signal.SIGTERM)
                web.wait(timeout=8)
            return {"requests":len(lat),"workers":WORKERS,"n":38,"rps":len(lat)/elapsed,"p95_ms":lat[int(.95*len(lat))-1],"p99_ms":lat[int(.99*len(lat))-1],"cpu_window_s":CPU_SECONDS,"profile_requests":samples}
        finally:
            p.terminate()
            p.wait(timeout=10)

def main():
    with tempfile.TemporaryDirectory() as td:
        tmp=Path(td)
        binary=tmp/"fib"
        sp.run(["go","build","-trimpath","-o",binary,"./cmd/api"],cwd=ROOT,check=True)
        source=tmp/"github.com/Vln4ik/tip-practices-09-16"
        source.mkdir(parents=True);(source/"pz13").symlink_to(ROOT, target_is_directory=True)
        measured={mode:profile_mode(mode,binary,tmp) for mode in ("slow","fast")}
        with (OUT/"bench.txt").open("w") as fp:
            sp.run(["go","test","-run","^$","-bench",".","-benchmem","-count=3","./internal/work"],cwd=ROOT,stdout=fp,check=True)
        (OUT/"measurement.json").write_text(json.dumps(measured,indent=2)+"\n")
        print(json.dumps(measured))
if __name__=="__main__":
    main()
