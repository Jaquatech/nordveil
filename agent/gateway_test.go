package main

import (
	"context"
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
