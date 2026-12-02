package main

import (
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Vln4ik/tip-practices/pz10/internal/core"
	router "github.com/Vln4ik/tip-practices/pz10/internal/http"
	"github.com/Vln4ik/tip-practices/pz10/internal/platform/config"
	"github.com/Vln4ik/tip-practices/pz10/internal/platform/jwt"
	"github.com/Vln4ik/tip-practices/pz10/internal/repo"
)

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	tokens, err := jwt.New(cfg.Algorithm, cfg.Secret, cfg.AccessTTL, cfg.RefreshTTL)
	if err != nil {
		return err
	}
	users, err := repo.NewMemory(cfg.DemoPassword)
	if err != nil {
		return err
	}
	service, err := core.NewService(users, tokens)
	if err != nil {
		return err
	}
	if cfg.Algorithm == "RS256" {
		signals := make(chan os.Signal, 1)
		stop := make(chan struct{})
		signal.Notify(signals, syscall.SIGHUP)
		defer signal.Stop(signals)
		defer close(stop)
		go func() {
			for {
				select {
				case <-signals:
					if err := tokens.Rotate(); err != nil {
						log.Print("rotation failed")
					} else {
						log.Print("signing key rotated")
					}
				case <-stop:
					return
				}
			}
		}()
	}
	server := http.Server{Addr: cfg.Address, Handler: router.New(service, tokens, log.Default()), ReadHeaderTimeout: 5 * time.Second}
	return server.ListenAndServe()
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
