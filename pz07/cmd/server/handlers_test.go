package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Vln4ik/tip-practices/pz07/internal/cache"
	"github.com/redis/go-redis/v9"
)

type fixture struct {
	handler http.Handler
	redis   *redis.Client
	ctx     context.Context
	key     string
}

func setup(t *testing.T) fixture {
	t.Helper()
	addr := os.Getenv("REDIS_TEST_ADDR")
	if addr == "" {
		t.Skip("real Redis required: run bash scripts/check.sh or set REDIS_TEST_ADDR")
	}
	password := os.Getenv("REDIS_TEST_PASSWORD")
	store := cache.New(addr, password)
	direct := redis.NewClient(&redis.Options{Addr: addr, Password: password, DB: 0})
	t.Cleanup(func() { direct.Close(); store.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	t.Cleanup(cancel)
	if err := store.Ping(ctx); err != nil {
		t.Fatal(err)
	}
	var suffix [12]byte
	if _, err := rand.Read(suffix[:]); err != nil {
		t.Fatal(err)
	}
	key := "pz7-test:" + hex.EncodeToString(suffix[:])
	t.Cleanup(func() {
		c, done := context.WithTimeout(context.Background(), 2*time.Second)
		defer done()
		if err := direct.Del(c, key).Err(); err != nil {
			t.Error(err)
		}
	})
	return fixture{handler: newHandler(store), redis: direct, ctx: ctx, key: key}
}

func call(h http.Handler, method, path string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, nil)
	res := httptest.NewRecorder()
	h.ServeHTTP(res, req)
	return res
}

func check(t *testing.T, res *httptest.ResponseRecorder, code int, body string) {
	t.Helper()
	if res.Code != code || res.Body.String() != body+"\n" {
		t.Fatalf("expected %d %q, got %d %q", code, body, res.Code, res.Body.String())
	}
	if res.Header().Get("Cache-Control") != "no-store" || !strings.HasPrefix(res.Header().Get("Content-Type"), "text/plain") {
		t.Fatalf("headers: %v", res.Header())
	}
}

func (f fixture) read(path string) *httptest.ResponseRecorder {
	return call(f.handler, "GET", path+"?"+url.Values{"key": {f.key}}.Encode())
}

func (f fixture) write(value string) *httptest.ResponseRecorder {
	return call(f.handler, "GET", "/set?"+url.Values{"key": {f.key}, "value": {value}}.Encode())
}

func (f fixture) expiry(t *testing.T) int64 {
	t.Helper()
	at, err := f.redis.Do(f.ctx, "PEXPIRETIME", f.key).Int64()
	if err != nil || at <= 0 {
		t.Fatalf("absolute expiry: %d, %v", at, err)
	}
	return at
}

func TestParametersAndMethods(t *testing.T) {
	h := newHandler(nil)
	for _, path := range []string{"/set?value=v", "/get", "/ttl?key="} {
		check(t, call(h, "GET", path), 400, "key required")
	}
	check(t, call(h, "GET", "/set?key=k"), 400, "value required")
	check(t, call(h, "GET", "/get?key=%ZZ"), 400, "invalid query string")
	for _, method := range []string{"HEAD", "POST", "DELETE"} {
		r := call(h, method, "/set?key=k&value=v")
		check(t, r, 405, "method not allowed")
		if r.Header().Get("Allow") != "GET" {
			t.Fatal("Allow header missing")
		}
	}
	if r := call(h, "GET", "/unknown"); r.Code != 404 {
		t.Fatalf("unknown route: %d", r.Code)
	}
}

func TestSetGetAndTTL(t *testing.T) {
	f := setup(t)
	check(t, f.write("hello"), 200, "OK: "+f.key+"=hello (TTL 10s)")
	check(t, f.read("/get"), 200, "VALUE: "+f.key+"=hello")
	if got, err := f.redis.Get(f.ctx, f.key).Result(); err != nil || got != "hello" {
		t.Fatalf("direct GET: %q, %v", got, err)
	}
	res := f.read("/ttl")
	if res.Code != 200 {
		t.Fatal(res.Code)
	}
	ttl, err := time.ParseDuration(strings.TrimSpace(strings.TrimPrefix(res.Body.String(), "TTL for "+f.key+": ")))
	if err != nil || ttl <= 0 || ttl > entryTTL {
		t.Fatalf("TTL response: %q", res.Body.String())
	}
	pttl, err := f.redis.PTTL(f.ctx, f.key).Result()
	if err != nil || pttl <= 0 || pttl > entryTTL {
		t.Fatalf("direct PTTL: %v, %v", pttl, err)
	}
}

func TestReadsPreserveExpiry(t *testing.T) {
	f := setup(t)
	check(t, f.write("v"), 200, "OK: "+f.key+"=v (TTL 10s)")
	at := f.expiry(t)
	for i := 0; i < 3; i++ {
		check(t, f.read("/get"), 200, "VALUE: "+f.key+"=v")
		if r := f.read("/ttl"); r.Code != 200 {
			t.Fatal(r.Code)
		}
	}
	if got := f.expiry(t); got != at {
		t.Fatalf("expiry moved from %d to %d", at, got)
	}
}

func TestOverwriteRenewsLifetime(t *testing.T) {
	f := setup(t)
	check(t, f.write("old"), 200, "OK: "+f.key+"=old (TTL 10s)")
	if err := f.redis.PExpire(f.ctx, f.key, 2*time.Second).Err(); err != nil {
		t.Fatal(err)
	}
	old := f.expiry(t)
	check(t, f.write("new"), 200, "OK: "+f.key+"=new (TTL 10s)")
	if got := f.expiry(t); got-old < 7900 {
		t.Fatalf("expiry was not renewed: %d / %d", old, got)
	}
	check(t, f.read("/get"), 200, "VALUE: "+f.key+"=new")
}

func TestExpirationAfterTenSeconds(t *testing.T) {
	f := setup(t)
	check(t, f.write("short-lived"), 200, "OK: "+f.key+"=short-lived (TTL 10s)")
	remaining, err := f.redis.PTTL(f.ctx, f.key).Result()
	if err != nil || remaining < 9*time.Second || remaining > entryTTL {
		t.Fatalf("initial lifetime: %s, %v", remaining, err)
	}
	time.Sleep(remaining + 50*time.Millisecond)
	check(t, f.read("/get"), 404, "key not found")
	check(t, f.read("/ttl"), 404, "key not found")
	if got, err := f.redis.Exists(f.ctx, f.key).Result(); err != nil || got != 0 {
		t.Fatalf("expired key exists: %d, %v", got, err)
	}
}

func TestMissingAndPersistentKeys(t *testing.T) {
	f := setup(t)
	check(t, f.read("/get"), 404, "key not found")
	check(t, f.read("/ttl"), 404, "key not found")
	if err := f.redis.Set(f.ctx, f.key, "permanent", 0).Err(); err != nil {
		t.Fatal(err)
	}
	check(t, f.read("/ttl"), 200, "TTL for "+f.key+": no expiration")
	check(t, f.read("/get"), 200, "VALUE: "+f.key+"=permanent")
}

func TestEncodedUnicodeAndDelimiters(t *testing.T) {
	f := setup(t)
	value := "чай & кофе + 100% / ё"
	check(t, f.write(value), 200, "OK: "+f.key+"="+value+" (TTL 10s)")
	check(t, f.read("/get"), 200, "VALUE: "+f.key+"="+value)
}

func TestRedisListCannotBeReadAsString(t *testing.T) {
	f := setup(t)
	if err := f.redis.RPush(f.ctx, f.key, "one", "two").Err(); err != nil {
		t.Fatal(err)
	}
	check(t, f.read("/get"), 409, "key holds a non-string value")
	check(t, f.read("/ttl"), 200, "TTL for "+f.key+": no expiration")
}

func TestBackendFailureIsNotACacheMiss(t *testing.T) {
	store := cache.New("127.0.0.1:6379", "")
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	h := newHandler(store)
	for _, path := range []string{"/get?key=k", "/ttl?key=k", "/set?key=k&value=v"} {
		check(t, call(h, "GET", path), 503, "cache unavailable")
	}
}

func TestConcurrentWritesKeepTTL(t *testing.T) {
	f := setup(t)
	const n = 8
	start := make(chan struct{})
	results := make(chan string, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			val := strconv.Itoa(i)
			r := f.write(val)
			if r.Code != 200 || r.Body.String() != fmt.Sprintf("OK: %s=%s (TTL 10s)\n", f.key, val) {
				results <- r.Body.String()
			}
		}(i)
	}
	close(start)
	wg.Wait()
	close(results)
	for err := range results {
		t.Fatal(err)
	}
	val, err := f.redis.Get(f.ctx, f.key).Int()
	if err != nil || val < 0 || val >= n {
		t.Fatalf("unexpected final value: %d, %v", val, err)
	}
	if tLeft, err := f.redis.PTTL(f.ctx, f.key).Result(); err != nil || tLeft <= 0 || tLeft > entryTTL {
		t.Fatalf("unexpected final TTL: %v, %v", tLeft, err)
	}
}
