package main

import (
	"bytes"
	"log"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

func TestAccessLog(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /hello", hello)
	mux.HandleFunc("GET /empty", func(http.ResponseWriter, *http.Request) {})
	mux.HandleFunc("GET /no-content", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	for _, tc := range []struct {
		method string
		path   string
		status int
	}{
		{"GET", "/hello", 200},
		{"GET", "/empty", 200},
		{"GET", "/no-content", 204},
		{"GET", "/unknown", 404},
		{"POST", "/hello", 405},
	} {
		t.Run(tc.method+tc.path, func(t *testing.T) {
			var buf bytes.Buffer
			handler := accessLog(mux, log.New(&buf, "", 0))
			res := httptest.NewRecorder()
			req := httptest.NewRequest(tc.method, tc.path+"?detail=private", nil)
			handler.ServeHTTP(res, req)
			want := "method=" + tc.method + " path=" + strconv.Quote(tc.path) +
				" status=" + strconv.Itoa(tc.status) + " duration="
			if res.Code != tc.status || !strings.HasPrefix(buf.String(), want) ||
				strings.Contains(buf.String(), "private") {
				t.Fatalf("status %d, log %q; want %d and prefix %q", res.Code, buf.String(), tc.status, want)
			}
		})
	}
}

func TestListenAddress(t *testing.T) {
	for port, expected := range map[string]string{"": "127.0.0.1:8080", "8181": "127.0.0.1:8181"} {
		if address, err := listenAddress(port); err != nil || address != expected {
			t.Errorf("port %q: address %q, error %v", port, address, err)
		}
	}
	for _, bad := range []string{"0", "-1", "65536", "x"} {
		if _, err := listenAddress(bad); err == nil {
			t.Errorf("accepted invalid port %q", bad)
		}
	}
}
