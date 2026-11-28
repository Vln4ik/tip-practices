package limit

import (
	"net/http/httptest"
	"testing"
	"time"
)

func TestWindow(t *testing.T) {
	l := New(5, 5*time.Minute)
	now := time.Now()
	l.now = func() time.Time { return now }
	r := httptest.NewRequest("POST", "/login", nil)
	w := httptest.NewRecorder()
	for i := 0; i < 5; i++ {
		if !l.Allow(w, r) {
			t.Fatal(i)
		}
	}
	if l.Allow(w, r) || w.Header().Get("Retry-After") == "" {
		t.Fatal("limit missing")
	}
	now = now.Add(5 * time.Minute)
	if !l.Allow(w, r) {
		t.Fatal("window did not reopen")
	}
}
