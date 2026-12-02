package httpx

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Vln4ik/tip-practices/pz12/docs"
	"github.com/Vln4ik/tip-practices/pz12/internal/core/service"
	"github.com/Vln4ik/tip-practices/pz12/internal/repo"
)

func TestDocumentedPageRange(t *testing.T) {
	router := Router(service.Service{Repo: repo.NewMemory()}, "local-test")
	docs.Mount(router)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/docs/swagger.json", nil))
	var spec struct {
		Paths map[string]struct {
			Get struct {
				Parameters []struct {
					Name             string
					Minimum, Maximum int
				}
			}
		}
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &spec); err != nil {
		t.Fatal(err)
	}
	for _, param := range spec.Paths["/notes"].Get.Parameters {
		if param.Name != "page" {
			continue
		}
		if param.Minimum != 1 || param.Maximum != 1_000_000 {
			t.Fatalf("documented page range is %d..%d", param.Minimum, param.Maximum)
		}
		for _, tc := range []struct{ page, status int }{
			{param.Minimum - 1, http.StatusBadRequest}, {param.Minimum, http.StatusOK},
			{param.Maximum, http.StatusOK}, {param.Maximum + 1, http.StatusBadRequest},
		} {
			res := httptest.NewRecorder()
			router.ServeHTTP(res, httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/v1/notes?page=%d", tc.page), nil))
			if res.Code != tc.status {
				t.Errorf("page %d: got %d, want %d", tc.page, res.Code, tc.status)
			}
		}
		return
	}
	t.Fatal("GET /notes does not document the page parameter")
}
