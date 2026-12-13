package webui

import (
	"embed"
	"io/fs"
	"net/http"
	"path"
	"strings"
)

//go:embed all:dist
var dist embed.FS

// Handler serves the embedded single-page application and falls back to
// index.html for client-side routes. API paths are left untouched.
func Handler() (http.Handler, error) {
	sub, err := fs.Sub(dist, "dist")
	if err != nil {
		return nil, err
	}

	files := http.FileServer(http.FS(sub))

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/v1/") || r.URL.Path == "/healthz" {
			http.NotFound(w, r)
			return
		}

		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if name == "" || name == "." {
			name = "index.html"
		}
		if _, err := fs.Stat(sub, name); err != nil {
			name = "index.html"
		}

		clone := r.Clone(r.Context())
		if name == "index.html" {
			// Let FileServer serve the directory index directly; requesting
			// /index.html would otherwise redirect to ./.
			clone.URL.Path = "/"
		} else {
			clone.URL.Path = "/" + name
		}
		files.ServeHTTP(w, clone)
	}), nil
}
