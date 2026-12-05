package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Jaquatech/nordveil/internal/release"
	"github.com/Jaquatech/nordveil/internal/schema"
)

func TestIngest(t *testing.T) {
	var stored string
	g := NewGateway(func(_ context.Context, rows []byte) error { stored += string(rows); return nil })
	g.Load([]release.API{{Slug: "sales", SchemaVersion: 1, TokenHashes: []string{release.HashToken("good")},
		Fields: []schema.Field{{Name: "orderId", Type: "string", Required: true}}}})

	cases := []struct {
		name, slug, token, body string
		status, rows            int
	}{
		{"single", "sales", "good", `{"orderId":"a","mail":"<EMAIL_1>"}`, 202, 1},
		{"batch", "sales", "good", `[{"orderId":"a"},{"orderId":"b"}]`, 202, 2},
		{"one bad record rejects the batch", "sales", "good", `[{"orderId":"a"},{}]`, 400, 0},
		{"not an object", "sales", "good", `[1]`, 400, 0},
		{"not json", "sales", "good", `{`, 400, 0},
		{"empty", "sales", "good", ``, 400, 0},
		{"empty batch", "sales", "good", `[]`, 400, 0},
		{"wrong token", "sales", "bad", `{"orderId":"a"}`, 401, 0},
		{"unknown api", "other", "good", `{"orderId":"a"}`, 401, 0},
	}
	for _, c := range cases {
		stored = ""
		req := httptest.NewRequest(http.MethodPost, "/v1/ingest/"+c.slug, strings.NewReader(c.body))
		req.Header.Set("Authorization", "Bearer "+c.token)
		res := httptest.NewRecorder()
		g.Routes().ServeHTTP(res, req)
		if res.Code != c.status || strings.Count(stored, "\n") != c.rows {
			t.Errorf("%s: status %d rows %q body %s", c.name, res.Code, stored, res.Body)
		}
		if c.name == "single" && !strings.Contains(stored, `"tagged_fields":["mail"]`) {
			t.Errorf("tagged field not marked: %s", stored)
		}
	}
}

func TestHealthCountsReleasedAPIs(t *testing.T) {
	health := func(g *Gateway) map[string]any {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
		res := httptest.NewRecorder()
		g.Routes().ServeHTTP(res, req)
		if res.Code != http.StatusOK {
			t.Fatalf("healthz status %d", res.Code)
		}
		var body map[string]any
		if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil {
			t.Fatalf("healthz body %s: %v", res.Body, err)
		}
		return body
	}
	check := func(name string, body map[string]any, want float64) {
		t.Helper()
		if body["status"] != "ok" {
			t.Errorf("%s: status %v", name, body["status"])
		}
		if got, ok := body["apis"].(float64); !ok || got != want {
			t.Errorf("%s: apis %v (%T), want %v", name, body["apis"], body["apis"], want)
		}
		if len(body) != 2 {
			t.Errorf("%s: unexpected fields in %v", name, body)
		}
	}

	g := NewGateway(func(context.Context, []byte) error { return nil })
	check("nothing loaded", health(g), 0)

	g.Load([]release.API{{Slug: "sales"}, {Slug: "orders"}})
	check("two loaded", health(g), 2)

	g.Load(nil)
	check("after Load(nil)", health(g), 0)
}
