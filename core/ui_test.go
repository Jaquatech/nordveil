package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	testIndex  = "<!doctype html><title>app</title>"
	testAsset  = "console.log('asset')"
	testSecret = "outside-the-ui-directory"
)

// newUITestServer lays out a UI directory with index.html and one asset, and a secret file beside it.
func newUITestServer(t *testing.T) (*Server, string) {
	t.Helper()
	base := t.TempDir()
	uiDir := filepath.Join(base, "ui")
	if err := os.MkdirAll(filepath.Join(uiDir, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(name, content string) {
		if err := os.WriteFile(filepath.Join(base, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("ui/index.html", testIndex)
	write("ui/assets/app.js", testAsset)
	write("secret.txt", testSecret)
	s, _ := newTestServer(t)
	s.uiDir = uiDir
	return s, base
}

func get(t *testing.T, h http.Handler, path string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	return serve(h, req)
}

func TestUIServesIndexWithHeaders(t *testing.T) {
	s, _ := newUITestServer(t)
	h := s.Routes()
	for _, p := range []string{"/", "/apis/x", "/apis/new", "/index.html"} {
		rec := get(t, h, p)
		if rec.Code != http.StatusOK || rec.Body.String() != testIndex {
			t.Fatalf("%s: status %d body %q", p, rec.Code, rec.Body.String())
		}
	}
	rec := get(t, h, "/")
	want := map[string]string{
		"Content-Security-Policy": "default-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'",
		"X-Content-Type-Options":  "nosniff",
		"Referrer-Policy":         "no-referrer",
		"Cache-Control":           "no-cache",
	}
	for k, v := range want {
		if got := rec.Header().Get(k); got != v {
			t.Errorf("%s = %q, want %q", k, got, v)
		}
	}
}

func TestUIServesAssetsWithCache(t *testing.T) {
	s, _ := newUITestServer(t)
	rec := get(t, s.Routes(), "/assets/app.js")
	if rec.Code != http.StatusOK || rec.Body.String() != testAsset {
		t.Fatalf("status %d body %q", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Cache-Control"); !strings.Contains(got, "immutable") {
		t.Errorf("Cache-Control = %q, want immutable", got)
	}
	if rec.Header().Get("Content-Security-Policy") == "" {
		t.Error("asset response has no CSP header")
	}
}

func TestUIUnknownAPIIsNotHTML(t *testing.T) {
	s, _ := newUITestServer(t)
	h := s.Routes()
	for _, p := range []string{"/api/nope", "/api", "/internal/nope"} {
		rec := get(t, h, p)
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s: status %d, want 404", p, rec.Code)
		}
		if strings.Contains(rec.Body.String(), testIndex) || strings.Contains(rec.Header().Get("Content-Type"), "text/html") {
			t.Errorf("%s: got HTML", p)
		}
	}
}

func TestAPIRoutesStillWork(t *testing.T) {
	s, _ := newUITestServer(t)
	h := s.Routes()
	rec := get(t, h, "/api/auth/me")
	if rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Body.String(), `"error"`) {
		t.Errorf("/api/auth/me: status %d body %q", rec.Code, rec.Body.String())
	}
	// /healthz needs Postgres, so only its route is checked: the mux must pick the health pattern, not the UI.
	mux, ok := h.(*http.ServeMux)
	if !ok {
		t.Fatalf("Routes returns %T, want *http.ServeMux", h)
	}
	if _, pattern := mux.Handler(httptest.NewRequest(http.MethodGet, "/healthz", nil)); pattern != "GET /healthz" {
		t.Errorf("/healthz matched %q", pattern)
	}
}

func TestUICannotReadOutsideDirectory(t *testing.T) {
	s, _ := newUITestServer(t)
	h := s.Routes()
	for _, p := range []string{"/../secret.txt", "/%2e%2e/secret.txt", "/assets/../../secret.txt", "/..%2fsecret.txt"} {
		rec := get(t, h, p)
		if strings.Contains(rec.Body.String(), testSecret) {
			t.Errorf("%s: leaked the file outside the UI directory", p)
		}
		// The handler itself, without the mux's redirect for unclean paths.
		direct := httptest.NewRecorder()
		s.serveUI(direct, httptest.NewRequest(http.MethodGet, p, nil))
		if strings.Contains(direct.Body.String(), testSecret) {
			t.Errorf("%s: serveUI leaked the file outside the UI directory", p)
		}
	}
}

func TestUIMissingDirectoryIsNotFound(t *testing.T) {
	s, _ := newUITestServer(t)
	s.uiDir = filepath.Join(t.TempDir(), "missing")
	if rec := get(t, s.Routes(), "/"); rec.Code != http.StatusNotFound {
		t.Errorf("status %d, want 404", rec.Code)
	}
}

func TestUIDirectoryIsNotListed(t *testing.T) {
	s, _ := newUITestServer(t)
	rec := get(t, s.Routes(), "/assets/")
	if strings.Contains(rec.Body.String(), "app.js") {
		t.Error("directory listing leaked")
	}
}
