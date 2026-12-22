// Package dashboard serves the static dashboard files embedded in the binary.
package dashboard

import (
	"embed"
	"fmt"
	"io/fs"
	"net/http"
	"path"
	"strings"
)

// embedded holds the built dashboard in dist, which has only .gitkeep until someone
// builds it, and a placeholder page to serve until then. The "all:" prefix keeps
// names that start with an underscore or a dot.
//
//go:embed all:dist all:placeholder
var embedded embed.FS

// fallbackPage is the page that starts client-side routing. A static Nuxt build
// always makes one, so it also tells whether the dashboard is built.
const fallbackPage = "200.html"

// contentPolicy lets the dashboard load only its own files, and keeps other sites from
// showing it in a frame. It also covers the HTML of a Message, because a page passes its
// policy on to a frame it fills itself. Inline scripts are allowed because Nuxt starts the
// dashboard with one.
const contentPolicy = "default-src 'self'; " +
	"script-src 'self' 'unsafe-inline'; " +
	"style-src 'self' 'unsafe-inline'; " +
	"img-src 'self' data:; " +
	"object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'"

// Handler returns a handler for every path outside the API. A path without a
// file gets the fallback page, so that the dashboard can route it in the browser.
func Handler() (http.Handler, error) {
	folder, fallback := "dist", fallbackPage
	if _, built := firstFile(embedded, path.Join(folder, fallback)); !built {
		folder, fallback = "placeholder", "index.html"
	}
	files, err := fs.Sub(embedded, folder)
	if err != nil {
		return nil, fmt.Errorf("read dashboard files: %w", err)
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", contentPolicy)
		w.Header().Set("Referrer-Policy", "no-referrer") // Page addresses hold Mailbox names.
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		file, ok := firstFile(files, name, path.Join(name, "index.html"))
		if !ok {
			file = fallback
		}
		// A new release changes the files, so browsers must ask again.
		w.Header().Set("Cache-Control", "no-cache")
		http.ServeFileFS(w, r, files, file)
	}), nil
}

// firstFile returns the first of names that is a file, not a folder.
func firstFile(files fs.FS, names ...string) (string, bool) {
	for _, name := range names {
		info, err := fs.Stat(files, name)
		if err == nil && info.Mode().IsRegular() {
			return name, true
		}
	}
	return "", false
}
