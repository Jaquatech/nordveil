package main

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCheckDashboardDef(t *testing.T) {
	half := tile{ReportID: 1, Width: "half"}
	cases := []struct {
		name    string
		def     dashboardDef
		wantErr bool
	}{
		{"valid", dashboardDef{RefreshSeconds: 30, Tiles: []tile{half, {ReportID: 2, Width: "full"}}}, false},
		{"quarter third two-thirds", dashboardDef{RefreshSeconds: 30, Tiles: []tile{
			{ReportID: 1, Width: "quarter", Accent: "blue"},
			{ReportID: 2, Width: "third", Accent: "green"},
			{ReportID: 3, Width: "two-thirds", Accent: "violet"},
			{ReportID: 4, Width: "quarter", Accent: "aurora"},
		}}, false},
		{"valid description", dashboardDef{Description: "Live sales overview", RefreshSeconds: 0, Tiles: []tile{half}}, false},
		{"valid group", dashboardDef{Group: "Sales", RefreshSeconds: 0, Tiles: []tile{half}}, false},
		{"group too long", dashboardDef{Group: strings.Repeat("a", 101), RefreshSeconds: 0, Tiles: []tile{half}}, true},
		{"group with NUL", dashboardDef{Group: "Sales\x00Team", RefreshSeconds: 0, Tiles: []tile{half}}, true},
		{"feed tile all apis", dashboardDef{RefreshSeconds: 30, Tiles: []tile{{Kind: "feed", Width: "half"}}}, false},
		{"feed tile one api", dashboardDef{RefreshSeconds: 30, Tiles: []tile{{Kind: "feed", API: "sales-data", Width: "half"}}}, false},
		{"feed tile with reportId", dashboardDef{RefreshSeconds: 0, Tiles: []tile{{Kind: "feed", ReportID: 1, Width: "half"}}}, true},
		{"feed tile bad slug", dashboardDef{RefreshSeconds: 0, Tiles: []tile{{Kind: "feed", API: "Bad Slug!", Width: "half"}}}, true},
		{"report tile with api", dashboardDef{RefreshSeconds: 0, Tiles: []tile{{Kind: "report", ReportID: 1, API: "sales-data", Width: "half"}}}, true},
		{"unknown tile kind", dashboardDef{RefreshSeconds: 0, Tiles: []tile{{Kind: "chart", ReportID: 1, Width: "half"}}}, true},
		{"description too long", dashboardDef{Description: strings.Repeat("a", 201), RefreshSeconds: 0, Tiles: []tile{half}}, true},
		{"invalid accent", dashboardDef{RefreshSeconds: 0, Tiles: []tile{{ReportID: 1, Width: "quarter", Accent: "pink"}}}, true},
		{"refresh off", dashboardDef{RefreshSeconds: 0, Tiles: []tile{half}}, false},
		{"no tiles", dashboardDef{RefreshSeconds: 5}, false},
		{"refresh 10", dashboardDef{RefreshSeconds: 10, Tiles: []tile{half}}, true},
		{"refresh negative", dashboardDef{RefreshSeconds: -5}, true},
		{"width wide", dashboardDef{RefreshSeconds: 0, Tiles: []tile{{ReportID: 1, Width: "wide"}}}, true},
		{"width empty", dashboardDef{RefreshSeconds: 0, Tiles: []tile{{ReportID: 1}}}, true},
		{"24 tiles", dashboardDef{Tiles: repeatTile(half, 24)}, false},
		{"25 tiles", dashboardDef{Tiles: repeatTile(half, 25)}, true},
	}
	for _, c := range cases {
		if err := checkDashboardDef(c.def); (err != nil) != c.wantErr {
			t.Errorf("%s: error %v, want error %v", c.name, err, c.wantErr)
		}
	}
}

func repeatTile(t tile, n int) []tile {
	out := make([]tile, n)
	for i := range out {
		out[i] = t
	}
	return out
}

func TestCheckTileReports(t *testing.T) {
	tiles := []tile{{ReportID: 1, Width: "half"}, {Kind: "feed", Width: "half"}, {ReportID: 7, Width: "full"}}
	if err := checkTileReports(tiles, []int64{1, 7, 9}); err != nil {
		t.Fatalf("existing reports refused: %v", err)
	}
	if err := checkTileReports(tiles, []int64{1}); err == nil {
		t.Fatal("unknown report id accepted")
	}
}

func TestDashboardStatusForBadDefinition(t *testing.T) {
	var re *reportError
	err := checkDashboardDef(dashboardDef{RefreshSeconds: 7})
	if !errors.As(err, &re) || re.status != http.StatusBadRequest {
		t.Fatalf("got %v, want a 400 report error", err)
	}
}

func TestDashboardRoutesNeedCredentials(t *testing.T) {
	s, _ := newTestServer(t)
	h := s.Routes()
	routes := []struct{ method, path string }{
		{http.MethodGet, "/api/dashboards"},
		{http.MethodGet, "/api/dashboards/1"},
		{http.MethodPost, "/api/dashboards"},
		{http.MethodPut, "/api/dashboards/1"},
		{http.MethodDelete, "/api/dashboards/1"},
	}
	for _, rt := range routes {
		if rec := serve(h, httptest.NewRequest(rt.method, rt.path, nil)); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s %s without credentials: got %d, want 401", rt.method, rt.path, rec.Code)
		}
	}
}

func TestDashboardWritesNeedHeaderForCookie(t *testing.T) {
	s, _ := newTestServer(t)
	h := s.Routes()
	c := signIn(t, s)
	routes := []struct{ method, path string }{
		{http.MethodPost, "/api/dashboards"},
		{http.MethodPut, "/api/dashboards/1"},
		{http.MethodDelete, "/api/dashboards/1"},
	}
	for _, rt := range routes {
		req := httptest.NewRequest(rt.method, rt.path, nil)
		req.AddCookie(c)
		if rec := serve(h, req); rec.Code != http.StatusForbidden {
			t.Errorf("%s %s with cookie and no header: got %d, want 403", rt.method, rt.path, rec.Code)
		}
	}
}
