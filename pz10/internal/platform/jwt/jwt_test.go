package jwt

import (
	"sync"
	"testing"
	"time"

	"github.com/Vln4ik/tip-practices/pz10/internal/core"
)

func TestModesLifetimeRotation(t *testing.T) {
	for _, mode := range []string{"RS256", "HS256"} {
		t.Run(mode, func(t *testing.T) {
			m, e := New(mode, make([]byte, 32), 15*time.Minute, 7*24*time.Hour)
			if e != nil {
				t.Fatal(e)
			}
			start := time.Now().Truncate(time.Second)
			m.now = func() time.Time { return start }
			p, e := m.Issue(core.User{ID: "2", Email: "user@example.test", Role: "user"})
			if e != nil {
				t.Fatal(e)
			}
			c, e := m.Access(p.Access)
			if e != nil || c.ExpiresAt.Sub(c.IssuedAt.Time) != 15*time.Minute {
				t.Fatal(c, e)
			}
			if _, e = m.Access(p.Refresh); e == nil {
				t.Fatal("refresh accepted as access")
			}
			if mode == "RS256" {
				old := m.active.id
				if e = m.Rotate(); e != nil || old != m.previous.id || old == m.active.id {
					t.Fatal(e)
				}
				if _, e = m.Access(p.Access); e != nil {
					t.Fatal(e)
				}
			}
			start = start.Add(16 * time.Minute)
			if _, e = m.Access(p.Access); e == nil {
				t.Fatal("expired access")
			}
			fresh, e := m.Renew(p.Refresh)
			if e != nil || fresh.Refresh == p.Refresh {
				t.Fatal(e)
			}
			if _, e = m.Renew(p.Refresh); e == nil {
				t.Fatal("used refresh")
			}
			start = start.Add(8 * 24 * time.Hour)
			if _, e = m.Renew(fresh.Refresh); e == nil {
				t.Fatal("expired refresh")
			}
		})
	}
}
func TestSingleRefreshWinner(t *testing.T) {
	m, _ := New("HS256", make([]byte, 32), time.Minute, time.Hour)
	p, _ := m.Issue(core.User{ID: "1", Email: "u@example.test", Role: "user"})
	var wg sync.WaitGroup
	out := make(chan bool, 4)
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); _, e := m.Renew(p.Refresh); out <- e == nil }()
	}
	wg.Wait()
	close(out)
	wins := 0
	for w := range out {
		if w {
			wins++
		}
	}
	if wins != 1 {
		t.Fatal(wins)
	}
}
