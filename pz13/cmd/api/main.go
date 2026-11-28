package main

import (
	"fmt"
	"github.com/Vln4ik/tip-practices-09-16/pz13/internal/work"
	"log"
	"net"
	"net/http"
	"net/http/pprof"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"
)

func main() {
	addr := os.Getenv("APP_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8080"
	}
	host, _, e := net.SplitHostPort(addr)
	if e != nil || !(host == "localhost" || net.ParseIP(host).IsLoopback()) {
		log.Fatal("use a loopback APP_ADDR")
	}
	fn := work.FibFast
	name := "FibFast(38)"
	if os.Getenv("FIB_MODE") == "slow" {
		fn = work.Fib
		name = "Fib(38)"
	}
	runtime.SetBlockProfileRate(1)
	runtime.SetMutexProfileFraction(1)
	runtime.MemProfileRate = 32768
	mux := http.NewServeMux()
	mux.HandleFunc("/debug/pprof/", pprof.Index)
	mux.HandleFunc("/debug/pprof/profile", pprof.Profile)
	mux.HandleFunc("/debug/pprof/symbol", pprof.Symbol)
	mux.HandleFunc("/debug/pprof/cmdline", pprof.Cmdline)
	mux.HandleFunc("/debug/pprof/trace", pprof.Trace)
	mux.HandleFunc("/work", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("timed") == "1" {
			defer work.Timer(name)()
		}
		fmt.Fprintln(w, fn(38))
	})
	// Two explicit lab probes make retained allocations and lock contention observable.
	var mu sync.Mutex
	var retained []string
	mux.HandleFunc("/sample/heap", func(w http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		retained = make([]string, 128)
		for i := range retained {
			retained[i] = strings.Repeat("x", 8192)
		}
		n := len(retained)
		mu.Unlock()
		fmt.Fprintln(w, n)
	})
	mux.HandleFunc("/sample/lock", func(w http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		time.Sleep(2 * time.Millisecond)
		mu.Unlock()
		fmt.Fprintln(w, "ok")
	})
	s := http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 3 * time.Second}
	log.Fatal(s.ListenAndServe())
}
