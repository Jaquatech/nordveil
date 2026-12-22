package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDocsListAndGet(t *testing.T) {
	fx := newFixture(t)
	h := fx.s.Routes()

	rec := call(h, http.MethodGet, "/api/docs", "", fx.cookies[roleAdmin])
	if rec.Code != http.StatusOK {
		t.Fatalf("list docs: %d %s", rec.Code, rec.Body)
	}
	var list struct {
		Docs []struct {
			Name  string `json:"name"`
			Title string `json:"title"`
		} `json:"docs"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for _, d := range list.Docs {
		if d.Title == "" {
			t.Errorf("empty title for doc %q", d.Name)
		}
		found[d.Name] = true
	}
	for _, want := range []string{"readme", "demo", "config_export", "hyshys_rules", "sizing", "use_cases"} {
		if !found[want] {
			t.Errorf("missing doc %q in %+v", want, list.Docs)
		}
	}

	doc := call(h, http.MethodGet, "/api/docs/readme", "", fx.cookies[roleAdmin])
	if doc.Code != http.StatusOK || !strings.Contains(doc.Body.String(), "Nordveil") {
		t.Fatalf("get readme: %d", doc.Code)
	}
	bad := call(h, http.MethodGet, "/api/docs/missing", "", fx.cookies[roleAdmin])
	if bad.Code != http.StatusNotFound {
		t.Fatalf("missing doc: got %d, want 404", bad.Code)
	}
	trav := call(h, http.MethodGet, "/api/docs/..%2F..%2Fetc%2Fpasswd", "", fx.cookies[roleAdmin])
	if trav.Code != http.StatusNotFound {
		t.Fatalf("traversal doc: got %d, want 404", trav.Code)
	}
}

func TestChangelogAndSystem(t *testing.T) {
	stubAgent := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/version":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"name":"nordveil-agent","version":"0.5.0","commit":"abc1234","built":"2026-12-22T12:00:00Z","goVersion":"go1.26.0"}`))
		case "/healthz":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"status":"ok","apis":3}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer stubAgent.Close()

	fx := newFixture(t)
	fx.s.agentURL = stubAgent.URL
	h := fx.s.Routes()

	cl := call(h, http.MethodGet, "/api/changelog", "", fx.cookies[roleAdmin])
	if cl.Code != http.StatusOK || !strings.Contains(cl.Body.String(), "## [0.5.0]") {
		t.Fatalf("changelog: %d", cl.Code)
	}

	sys := call(h, http.MethodGet, "/api/system", "", fx.cookies[roleAdmin])
	if sys.Code != http.StatusOK {
		t.Fatalf("system: %d %s", sys.Code, sys.Body)
	}
	body := sys.Body.String()
	for _, secret := range []string{testAdminToken, testInternalToken, testPassword} {
		if strings.Contains(body, secret) {
			t.Fatalf("system leaked secret")
		}
	}
	var parsed struct {
		Core struct {
			Version string `json:"version"`
		} `json:"core"`
		UI struct {
			Version string `json:"version"`
		} `json:"ui"`
		Agent struct {
			Reachable    bool   `json:"reachable"`
			Version      string `json:"version"`
			Commit       string `json:"commit"`
			ReleasedAPIs *int   `json:"releasedApis"`
		} `json:"agent"`
		Packages struct {
			NPM []any `json:"npm"`
			Go  []any `json:"go"`
		} `json:"packages"`
	}
	if err := json.Unmarshal(sys.Body.Bytes(), &parsed); err != nil {
		t.Fatal(err)
	}
	if parsed.Core.Version == "" || parsed.UI.Version != "0.5.0" {
		t.Fatalf("unexpected versions: core=%q ui=%q", parsed.Core.Version, parsed.UI.Version)
	}
	if !parsed.Agent.Reachable || parsed.Agent.Commit != "abc1234" || parsed.Agent.ReleasedAPIs == nil || *parsed.Agent.ReleasedAPIs != 3 {
		t.Fatalf("unexpected agent status: %+v", parsed.Agent)
	}
	if len(parsed.Packages.NPM) == 0 || len(parsed.Packages.Go) == 0 {
		t.Fatalf("expected packages, got npm=%d go=%d", len(parsed.Packages.NPM), len(parsed.Packages.Go))
	}
}
