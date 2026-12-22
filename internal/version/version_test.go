package version

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime/debug"
	"testing"
)

func TestCurrentUsesLdflagsAndTruncatesCommit(t *testing.T) {
	resetForTest()
	origCommit, origBuilt := Commit, Built
	defer func() { Commit, Built = origCommit, origBuilt; resetForTest() }()

	Commit = "3dbb43babcdef123456"
	Built = "2026-12-22T12:00:00Z"

	got := Current("nordveil-core")
	if got.Name != "nordveil-core" || got.Version != Version || got.Commit != "3dbb43b" || got.Built != Built || got.GoVersion == "" {
		t.Fatalf("unexpected info: %+v", got)
	}
}

func TestCurrentFallsBackToCheckoutHead(t *testing.T) {
	resetForTest()
	origCommit, origBuilt, origBI, origWD := Commit, Built, readBuildInfo, getwd
	defer func() {
		Commit, Built, readBuildInfo, getwd = origCommit, origBuilt, origBI, origWD
		resetForTest()
	}()

	Commit, Built = "", ""
	readBuildInfo = func() (*debug.BuildInfo, bool) { return nil, false }
	tmp := t.TempDir()
	refDir := filepath.Join(tmp, ".git", "refs", "heads")
	if err := os.MkdirAll(refDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tmp, ".git", "HEAD"), []byte("ref: refs/heads/main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(refDir, "main"), []byte("0123456789abcdef\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	getwd = func() (string, error) { return tmp, nil }

	rec := httptest.NewRecorder()
	Handler("nordveil-agent")(rec, httptest.NewRequest(http.MethodGet, "/version", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	var got Info
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Name != "nordveil-agent" || got.Commit != "0123456" || got.Built != unknown {
		t.Fatalf("got %+v", got)
	}
}
