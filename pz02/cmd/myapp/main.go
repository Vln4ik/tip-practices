package main

import (
	"log"
	"os"

	"example.com/pz2/myapp/internal/app"
)

func main() {
	addr := os.Getenv("MYAPP_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8080"
	}
	if err := app.Run(addr); err != nil {
		log.Fatal(err)
	}
}
