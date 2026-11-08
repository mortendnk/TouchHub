// Package web embeds the built web UI (Vite output in dist/) and serves it
// as a single page app.
package web

import (
	"embed"
	"io/fs"
	"net/http"
	"path"
	"strings"
)

//go:embed all:dist
var dist embed.FS

// Client-side routes of the single page app; everything else that is not a
// file in dist/ stays a 404 so speakers calling unknown cloud paths do not
// receive HTML.
var appRoutes = map[string]bool{"": true, "control": true, "manage": true, "music": true, "rooms": true, "speaker": true, "login": true, "setup": true}

// Handler serves the UI. When the UI was not built (go build without
// `make web`), it answers with a short hint instead.
func Handler() http.Handler {
	root, _ := fs.Sub(dist, "dist")
	files := http.FileServerFS(root)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.NotFound(w, r)
			return
		}

		p := strings.TrimPrefix(path.Clean(r.URL.Path), "/")

		if p != "" {
			if fi, err := fs.Stat(root, p); err == nil && !fi.IsDir() {
				if strings.HasPrefix(p, "assets/") {
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				} else {
					w.Header().Set("Cache-Control", "no-cache")
				}

				files.ServeHTTP(w, r)

				return
			}
		}

		first, _, _ := strings.Cut(p, "/")
		if !appRoutes[first] {
			http.NotFound(w, r)
			return
		}

		index, err := fs.ReadFile(root, "index.html")
		if err != nil {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte("TouchHub web UI is not built into this binary. Run `make web` and rebuild, or use the API at /api/v1.\n"))

			return
		}

		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = w.Write(index)
	})
}
