package docs

import (
	"embed"
	"encoding/json"
	"github.com/go-chi/chi/v5"
	"io/fs"
	"net/http"
)

//go:embed static/* swagger.json swagger.yaml openapi.yaml
var files embed.FS

func Mount(r *chi.Mux) {
	page := func(name, kind string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			data, e := files.ReadFile(name)
			if e != nil {
				http.Error(w, "missing embedded resource", 500)
				return
			}
			w.Header().Set("Content-Type", kind)
			_, _ = w.Write(data)
		}
	}
	for _, s := range []string{"/docs", "/docs/", "/docs/index.html"} {
		r.Get(s, page("static/swagger.html", "text/html; charset=utf-8"))
	}
	r.Get("/redoc", page("static/redoc.html", "text/html; charset=utf-8"))
	r.Get("/docs/swagger.json", func(w http.ResponseWriter, req *http.Request) {
		data, e := files.ReadFile("swagger.json")
		var spec map[string]any
		if e != nil || json.Unmarshal(data, &spec) != nil {
			http.Error(w, "invalid spec", 500)
			return
		}
		spec["host"] = req.Host
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(spec)
	})
	r.Get("/docs/openapi.yaml", page("openapi.yaml", "application/yaml"))
	assets, _ := fs.Sub(files, "static")
	r.Handle("/assets/*", http.StripPrefix("/assets/", http.FileServer(http.FS(assets))))
}
