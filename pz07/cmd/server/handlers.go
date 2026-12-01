package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/Vln4ik/tip-practices/pz07/internal/cache"
)

const entryTTL = 10 * time.Second

type api struct{ store *cache.Cache }

func newHandler(store *cache.Cache) http.Handler {
	h := api{store: store}
	mux := http.NewServeMux()
	mux.HandleFunc("/set", withKey(h.set))
	mux.HandleFunc("/get", withKey(h.get))
	mux.HandleFunc("/ttl", withKey(h.ttl))
	return mux
}

func withKey(next func(context.Context, http.ResponseWriter, string, url.Values)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", http.MethodGet)
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		q, err := url.ParseQuery(r.URL.RawQuery)
		if err != nil {
			http.Error(w, "invalid query string", http.StatusBadRequest)
			return
		}
		key := q.Get("key")
		if key == "" {
			http.Error(w, "key required", http.StatusBadRequest)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		next(ctx, w, key, q)
	}
}

func (h api) set(ctx context.Context, w http.ResponseWriter, key string, q url.Values) {
	value := q.Get("value")
	if value == "" {
		http.Error(w, "value required", http.StatusBadRequest)
		return
	}
	if err := h.store.Set(ctx, key, value, entryTTL); err != nil {
		writeCacheError(w, err)
		return
	}
	fmt.Fprintf(w, "OK: %s=%s (TTL %s)\n", key, value, entryTTL)
}

func (h api) get(ctx context.Context, w http.ResponseWriter, key string, _ url.Values) {
	value, err := h.store.Get(ctx, key)
	if err != nil {
		writeCacheError(w, err)
		return
	}
	fmt.Fprintf(w, "VALUE: %s=%s\n", key, value)
}

func (h api) ttl(ctx context.Context, w http.ResponseWriter, key string, _ url.Values) {
	remaining, err := h.store.TTL(ctx, key)
	if err != nil {
		writeCacheError(w, err)
		return
	}
	if remaining == cache.NoExpiration {
		fmt.Fprintf(w, "TTL for %s: no expiration\n", key)
		return
	}
	fmt.Fprintf(w, "TTL for %s: %s\n", key, remaining)
}

func writeCacheError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, cache.ErrNotFound):
		http.Error(w, "key not found", http.StatusNotFound)
	case errors.Is(err, cache.ErrWrongType):
		http.Error(w, "key holds a non-string value", http.StatusConflict)
	default:
		http.Error(w, "cache unavailable", http.StatusServiceUnavailable)
	}
}
