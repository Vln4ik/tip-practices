package main

import (
	"context"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"sync"
	"testing"
	"time"
)

func TestListenAddress(t *testing.T) {
	for port, expected := range map[string]string{"": "127.0.0.1:8080", "8091": "127.0.0.1:8091"} {
		if got, err := listenAddress(port); err != nil || got != expected {
			t.Errorf("port %q: address %q, err %v", port, got, err)
		}
	}
	for _, bad := range []string{"x", "0", "-1", "65536"} {
		if _, err := listenAddress(bad); err == nil {
			t.Errorf("accepted invalid PORT %q", bad)
		}
	}
}

func TestGracefulShutdownDrainsActiveRequest(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	entered, resume, draining := make(chan struct{}), make(chan struct{}), make(chan struct{})
	var once sync.Once
	release := func() { once.Do(func() { close(resume) }) }
	defer release()
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		close(entered)
		<-resume // the test decides exactly when the in-flight request can finish
		fmt.Fprint(w, "completed")
	})}
	srv.RegisterOnShutdown(func() { close(draining) })
	stopped := make(chan error, 1)
	go func() { stopped <- serve(ctx, srv, ln, log.New(io.Discard, "", 0)) }()

	response := make(chan string, 1)
	client := &http.Client{Timeout: 4 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
	go func() {
		res, err := client.Get("http://" + ln.Addr().String() + "/")
		if err != nil {
			response <- err.Error()
			return
		}
		defer res.Body.Close()
		body, err := io.ReadAll(res.Body)
		if err != nil {
			response <- err.Error()
			return
		}
		response <- fmt.Sprintf("%d %s", res.StatusCode, body)
	}()
	wait := func(ch <-chan struct{}, what string) {
		t.Helper()
		select {
		case <-ch:
		case <-time.After(3 * time.Second):
			t.Fatalf("timeout: %s", what)
		}
	}
	wait(entered, "handler accepted the request")
	cancel()
	wait(draining, "shutdown began")
	if conn, err := net.DialTimeout("tcp", ln.Addr().String(), 300*time.Millisecond); err == nil {
		conn.Close()
		t.Fatal("new connection accepted after shutdown began")
	}
	select {
	case err := <-stopped:
		t.Fatalf("server returned before the active handler finished: %v", err)
	default:
	}
	t.Log("listener closed; active request still running")
	release()
	select {
	case got := <-response:
		if got != "200 completed" {
			t.Fatalf("active request failed: %q", got)
		}
		t.Log("active response:", got)
	case <-time.After(4 * time.Second):
		t.Fatal("timeout waiting for active response")
	}
	select {
	case err := <-stopped:
		if err != nil {
			t.Fatal(err)
		}
		t.Log("server finished cleanly after the response")
	case <-time.After(4 * time.Second):
		t.Fatal("timeout waiting for server to stop")
	}
}
