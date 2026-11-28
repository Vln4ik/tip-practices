package handlers

import (
	"net/http"
	"time"

	"example.com/pz2/myapp/utils"
)

type pingResponse struct {
	Status string `json:"status"`
	Time   string `json:"time"`
}

// Ping returns the current UTC time and service status.
func Ping(w http.ResponseWriter, _ *http.Request) {
	utils.WriteJSON(w, http.StatusOK, pingResponse{
		Status: "ok",
		Time:   time.Now().UTC().Format(time.RFC3339),
	})
}
