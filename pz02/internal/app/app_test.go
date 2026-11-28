package app

import (
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestPingAndRequestID(t *testing.T) {
	service := newHandler()
	seen := make(map[string]bool)
	for _, supplied := range []string{"", "", "demo-123"} {
		req := httptest.NewRequest(http.MethodGet, "/ping", nil)
		if supplied != "" {
			req.Header.Set("X-Request-Id", supplied)
		}
		res := httptest.NewRecorder()
		before := time.Now().UTC().Truncate(time.Second)
		service.ServeHTTP(res, req)
		after := time.Now().UTC()
		if res.Code != http.StatusOK || res.Header().Get("Content-Type") != "application/json; charset=utf-8" {
			t.Fatalf("unexpected ping response: %d %v", res.Code, res.Header())
		}
		var ping struct{ Status, Time string }
		if err := json.Unmarshal(res.Body.Bytes(), &ping); err != nil || ping.Status != "ok" {
			t.Fatalf("unexpected body %q (%v)", res.Body.String(), err)
		}
		stamp, err := time.Parse(time.RFC3339, ping.Time)
		if err != nil || !strings.HasSuffix(ping.Time, "Z") || stamp.Before(before) || stamp.After(after) {
			t.Fatalf("timestamp outside the request's UTC interval: %q", ping.Time)
		}
		got := res.Header().Get("X-Request-Id")
		if supplied != "" {
			if got != supplied {
				t.Fatalf("supplied ID %q, returned %q", supplied, got)
			}
			continue
		}
		decoded, err := hex.DecodeString(got)
		if err != nil || len(decoded) != 8 || seen[got] {
			t.Fatalf("unexpected generated request ID %q", got)
		}
		seen[got] = true
	}
}

func TestJSONErrorRoutes(t *testing.T) {
	service := newHandler()
	for _, tc := range []struct {
		path, message string
		code          int
	}{
		{"/fail", "bad_request_example", http.StatusBadRequest},
		{"/missing", "not_found", http.StatusNotFound},
	} {
		t.Run(tc.path, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			req.Header.Set("X-Request-Id", "trace-error")
			res := httptest.NewRecorder()
			service.ServeHTTP(res, req)
			var body map[string]string
			err := json.Unmarshal(res.Body.Bytes(), &body)
			if err != nil || len(body) != 1 || body["error"] != tc.message || res.Code != tc.code ||
				res.Header().Get("Content-Type") != "application/json; charset=utf-8" ||
				res.Header().Get("X-Request-Id") != "trace-error" {
				t.Fatalf("unexpected error response: %d %v %q", res.Code, res.Header(), res.Body.String())
			}
		})
	}
}
