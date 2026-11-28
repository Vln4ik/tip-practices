package httpx

import (
	"github.com/Vln4ik/tip-practices-09-16/pz12/internal/core/service"
	"github.com/Vln4ik/tip-practices-09-16/pz12/internal/repo"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLifecycle(t *testing.T) {
	r := Router(service.Service{Repo: repo.NewMemory()}, "test-only")
	const p = "/api/v1/notes"
	for _, x := range []struct {
		method, path, body string
		code               int
	}{{"GET", p, "", 200}, {"POST", p, `{"title":"First","content":"one"}`, 201}, {"GET", p + "/1", "", 200}, {"PATCH", p + "/1", `{"content":"two"}`, 200}, {"DELETE", p + "/1", "", 204}, {"GET", p + "/1", "", 404}, {"POST", p, "{}", 400}} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(x.method, x.path, strings.NewReader(x.body))
		req.Header.Set("Authorization", "Bearer test-only")
		r.ServeHTTP(rec, req)
		if rec.Code != x.code {
			t.Fatalf("%s %s = %d %s", x.method, x.path, rec.Code, rec.Body.String())
		}
	}
}
