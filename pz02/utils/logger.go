package utils

import (
	"crypto/rand"
	"encoding/hex"
	"log"
	"net/http"
)

// LogRequest records the ID returned to the client alongside its peer address.
func LogRequest(r *http.Request, id string) {
	log.Printf("remote=%q method=%s path=%q request_id=%q", r.RemoteAddr, r.Method, r.URL.Path, id)
}

// NewID16 returns eight random bytes encoded as sixteen hexadecimal characters.
func NewID16() (string, error) {
	var random [8]byte
	if _, err := rand.Read(random[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(random[:]), nil
}
