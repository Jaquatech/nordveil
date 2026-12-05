package main

import (
	"bytes"
	"io/fs"
	"net/http"
	"os"
	"path"
	"strings"
	"time"

	"github.com/Jaquatech/nordveil/internal/web"
)

const (
	defaultUIDir = "/ui"
	uiCSP        = "default-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'"
)

// uiDirFromEnv returns the built UI directory: UI_DIR, or /ui in the container.
func uiDirFromEnv() string {
	if dir := os.Getenv("UI_DIR"); dir != "" {
		return dir
	}
	return defaultUIDir
}

// serveUI serves the built UI. A GET for a file that exists is served as is; any other GET outside
// /api/ and /internal/ gets index.html, so the hash-routed app can load. API paths never get HTML.
func (s *Server) serveUI(w http.ResponseWriter, r *http.Request) {
	if isAPIPath(r.URL.Path) {
		web.Error(w, http.StatusNotFound, "not found")
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.NotFound(w, r)
		return
	}
	h := w.Header()
	h.Set("Content-Security-Policy", uiCSP)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")

	root := os.DirFS(s.uiDir)
	name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
	if name != "" && name != "index.html" && isFile(root, name) {
		if strings.HasPrefix(name, "assets/") {
			h.Set("Cache-Control", "public, max-age=31536000, immutable")
		}
		serveFile(w, r, root, name)
		return
	}
	h.Set("Cache-Control", "no-cache")
	if !isFile(root, "index.html") {
		http.NotFound(w, r)
		return
	}
	serveFile(w, r, root, "index.html")
}

func isAPIPath(p string) bool {
	return p == "/api" || strings.HasPrefix(p, "/api/") || p == "/internal" || strings.HasPrefix(p, "/internal/")
}

// isFile reports whether name is a regular file inside root. Names that are not valid fs paths are refused.
func isFile(root fs.FS, name string) bool {
	if !fs.ValidPath(name) {
		return false
	}
	info, err := fs.Stat(root, name)
	return err == nil && info.Mode().IsRegular()
}

func serveFile(w http.ResponseWriter, r *http.Request, root fs.FS, name string) {
	data, err := fs.ReadFile(root, name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(data))
}
