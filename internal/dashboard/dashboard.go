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

// embedded holds the built dashboard, or a placeholder page until there is one.
// The "all:" prefix keeps folders whose names start with an underscore.
//
//go:embed all:files
var embedded embed.FS

// fallbackPages are the pages that can start client-side routing, best first. A
// static Nuxt build makes 200.html for this. The placeholder has only index.html.
var fallbackPages = []string{"200.html", "index.html"}

// Handler returns a handler for every path outside the API. A path without a
// file gets the fallback page, so that the dashboard can route it in the browser.
func Handler() (http.Handler, error) {
	files, err := fs.Sub(embedded, "files")
	if err != nil {
		return nil, fmt.Errorf("read dashboard files: %w", err)
	}
	fallback, ok := firstFile(files, fallbackPages...)
	if !ok {
		return nil, fmt.Errorf("dashboard files hold none of %v", fallbackPages)
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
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
