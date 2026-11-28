package limit

import (
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"
)

type bucket struct {
	count int
	until time.Time
}
type Limiter struct {
	mu     sync.Mutex
	items  map[string]bucket
	max    int
	window time.Duration
	now    func() time.Time
}

func New(max int, window time.Duration) *Limiter {
	return &Limiter{items: make(map[string]bucket), max: max, window: window, now: time.Now}
}

// Allow uses the socket peer; a client-supplied forwarding header is not trusted.
func (l *Limiter) Allow(w http.ResponseWriter, r *http.Request) bool {
	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		ip = r.RemoteAddr
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	for k, v := range l.items {
		if !now.Before(v.until) {
			delete(l.items, k)
		}
	}
	b, ok := l.items[ip]
	if !ok {
		b.until = now.Add(l.window)
	}
	if b.count >= l.max {
		w.Header().Set("Retry-After", strconv.FormatInt(1+int64(b.until.Sub(now)/time.Second), 10))
		return false
	}
	b.count++
	l.items[ip] = b
	return true
}
