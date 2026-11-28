package utils

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestEncodingFailureReturnsJSON500(t *testing.T) {
	res := httptest.NewRecorder()
	WriteJSON(res, http.StatusOK, make(chan int))
	var got JSONError
	if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil || got.Error != "internal_error" ||
		res.Code != http.StatusInternalServerError || res.Header().Get("Content-Type") != "application/json; charset=utf-8" {
		t.Fatalf("unexpected encoding failure response: %d %v %q", res.Code, res.Header(), res.Body.String())
	}
}
