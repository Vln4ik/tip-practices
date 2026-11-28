package utils

import (
	"encoding/json"
	"log"
	"net/http"
)

type JSONError struct {
	Error string `json:"error"`
}

// WriteJSON encodes the response before sending its HTTP status.
func WriteJSON(w http.ResponseWriter, status int, value any) {
	body, err := json.Marshal(value)
	if err != nil {
		log.Printf("encode JSON response: %v", err)
		status = http.StatusInternalServerError
		body = []byte(`{"error":"internal_error"}`)
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if _, err := w.Write(append(body, '\n')); err != nil {
		log.Printf("write JSON response: %v", err)
	}
}

// WriteErr gives application errors the same JSON shape.
func WriteErr(w http.ResponseWriter, status int, message string) {
	WriteJSON(w, status, JSONError{Error: message})
}
