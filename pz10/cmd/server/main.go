package main

import (
	router "github.com/Vln4ik/tip-practices-09-16/pz10/internal/http"
	"github.com/Vln4ik/tip-practices-09-16/pz10/internal/token"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func env(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}
func duration(k, d string) time.Duration {
	v, e := time.ParseDuration(env(k, d))
	if e != nil {
		log.Fatalf("invalid %s", k)
	}
	return v
}
func main() {
	password := os.Getenv("DEMO_PASSWORD")
	if len(password) < 8 || len(password) > 72 {
		log.Fatal("DEMO_PASSWORD must be 8..72 bytes")
	}
	mode := env("JWT_ALG", "RS256")
	m, e := token.New(mode, []byte(os.Getenv("JWT_SECRET")), duration("JWT_TTL", "15m"), duration("JWT_REFRESH_TTL", "168h"))
	if e != nil {
		log.Fatal(e)
	}
	h, e := router.Build(m, password, log.Default())
	if e != nil {
		log.Fatal(e)
	}
	if mode == "RS256" {
		ch := make(chan os.Signal, 1)
		signal.Notify(ch, syscall.SIGHUP)
		go func() {
			for range ch {
				if e := m.Rotate(); e != nil {
					log.Print("rotation failed")
				} else {
					log.Print("signing key rotated")
				}
			}
		}()
	}
	addr := env("APP_ADDR", "127.0.0.1:"+env("APP_PORT", "8080"))
	s := http.Server{Addr: addr, Handler: h, ReadHeaderTimeout: 5 * time.Second}
	log.Fatal(s.ListenAndServe())
}
