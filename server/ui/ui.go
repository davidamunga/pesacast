// Package ui serves the admin's pages. `pnpm build:ui` puts them in dist/app, and they are built into
// the binary.
package ui

import (
	"bytes"
	"compress/gzip"
	"crypto/rand"
	"embed"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"time"
)

//go:embed all:dist
var dist embed.FS

// The build writes this where each page needs its own nonce. See vite.config.ts.
const nonceMark = "PAGE_NONCE"

// Handler serves the pages that were built into this binary.
func Handler() http.Handler {
	files, err := fs.Sub(dist, "dist/app")
	if err != nil {
		panic(err) // the name above is not a valid path
	}
	return serve(files)
}

func serve(files fs.FS) http.Handler {
	index, err := fs.ReadFile(files, "index.html")
	if err != nil {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, "This build has no pages. Run pnpm --filter pesacast-server build:ui, then build again.", http.StatusServiceUnavailable)
		})
	}
	small := compressed(files)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "Not allowed.", http.StatusMethodNotAllowed)
			return
		}
		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		// Only files have a dot or are in assets. Every other address is a page, and the app in the
		// browser knows which one.
		if strings.Contains(name[strings.LastIndex(name, "/")+1:], ".") || name == "assets" || strings.HasPrefix(name, "assets/") {
			file(w, r, files, small, name)
			return
		}
		page(w, index)
	})
}

func page(w http.ResponseWriter, index []byte) {
	nonce := rand.Text()
	h := w.Header()
	h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self' 'nonce-"+nonce+"'; "+
		"img-src 'self'; font-src 'self'; connect-src 'self'; form-action 'none'; frame-ancestors 'none'; base-uri 'none'")
	h.Set("Cache-Control", "no-store") // the nonce works once
	h.Set("Content-Type", "text/html; charset=utf-8")
	w.Write(bytes.ReplaceAll(index, []byte(nonceMark), []byte(nonce)))
}

func file(w http.ResponseWriter, r *http.Request, files fs.FS, small map[string][]byte, name string) {
	info, err := fs.Stat(files, name)
	if err != nil || info.IsDir() || name == "index.html" {
		w.Header().Set("Cache-Control", "no-store")
		http.Error(w, "Not found.", http.StatusNotFound)
		return
	}
	h := w.Header()
	if strings.HasPrefix(name, "assets/") {
		h.Set("Cache-Control", "public, max-age=31536000, immutable") // the name changes with the content
	}
	if zipped, ok := small[name]; ok {
		h.Set("Vary", "Accept-Encoding")
		if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
			h.Set("Content-Encoding", "gzip")
			http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(zipped))
			return
		}
	}
	http.ServeFileFS(w, r, files, name)
}

// compressed holds the scripts and styles as gzip: a third of the size, on what may be a slow phone.
func compressed(files fs.FS) map[string][]byte {
	small := map[string][]byte{}
	for _, kind := range []string{"assets/*.js", "assets/*.css"} {
		names, _ := fs.Glob(files, kind)
		for _, name := range names {
			data, err := fs.ReadFile(files, name)
			if err != nil {
				continue
			}
			var b bytes.Buffer
			z := gzip.NewWriter(&b)
			z.Write(data)
			z.Close()
			small[name] = b.Bytes()
		}
	}
	return small
}
