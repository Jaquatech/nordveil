package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Jaquatech/nordveil/internal/schema"
)

var goodFields = []schema.Field{{Name: "orderId", Type: "string", Required: true, Reportable: true}}

func TestValidateUpdate(t *testing.T) {
	cases := []struct {
		name    string
		in      apiInfo
		wantErr bool
	}{
		{"valid", apiInfo{Name: "Sales", Fields: goodFields}, false},
		{"same slug repeated", apiInfo{Slug: "sales", Name: "Sales", Fields: goodFields}, false},
		{"slug changed", apiInfo{Slug: "other", Name: "Sales", Fields: goodFields}, true},
		{"empty name", apiInfo{Name: "   ", Fields: goodFields}, true},
		{"no fields", apiInfo{Name: "Sales"}, true},
		{"bad field type", apiInfo{Name: "Sales", Fields: []schema.Field{{Name: "a", Type: "text"}}}, true},
		{"bad field name", apiInfo{Name: "Sales", Fields: []schema.Field{{Name: "1a", Type: "string"}}}, true},
	}
	for _, c := range cases {
		if err := validateUpdate("sales", c.in); (err != nil) != c.wantErr {
			t.Errorf("%s: error %v, want error %v", c.name, err, c.wantErr)
		}
	}
}

// The create and update paths store the field list that checkDefinition checked, so a decimal field
// without decimals is stored with the default.
func TestCheckDefinitionStoresDecimalDefault(t *testing.T) {
	fields := []schema.Field{{Name: "amount", Type: "decimal", Required: true}}
	if err := checkDefinition("Sales", fields); err != nil {
		t.Fatal(err)
	}
	if fields[0].Decimals == nil || *fields[0].Decimals != 2 {
		t.Fatalf("stored decimals %v, want 2", fields[0].Decimals)
	}
}

// calls records the order in which fake steps ran.
type calls struct{ order []string }

func (c *calls) step(name string, err error) func(context.Context, string) error {
	return func(context.Context, string) error {
		c.order = append(c.order, name)
		return err
	}
}

func (c *calls) remove(err error) func(context.Context, string) (bool, error) {
	return func(context.Context, string) (bool, error) {
		c.order = append(c.order, "remove")
		return true, err
	}
}

func TestDeleteAPIRowsDeletesRecordsFirst(t *testing.T) {
	boom := errors.New("clickhouse down")
	var c calls
	found, err := deleteAPIRows(context.Background(), c.step("purge", boom), c.remove(nil), "sales")
	if !errors.Is(err, boom) || found {
		t.Fatalf("found %v, err %v", found, err)
	}
	if len(c.order) != 1 || c.order[0] != "purge" {
		t.Fatalf("API row removed after failed purge: %v", c.order)
	}

	var ok calls
	found, err = deleteAPIRows(context.Background(), ok.step("purge", nil), ok.remove(nil), "sales")
	if err != nil || !found {
		t.Fatalf("found %v, err %v", found, err)
	}
	if len(ok.order) != 2 || ok.order[0] != "purge" || ok.order[1] != "remove" {
		t.Fatalf("order %v, want purge then remove", ok.order)
	}
}

func TestInsertAPIRowsPurgesAfterInsert(t *testing.T) {
	ctx := context.Background()
	duplicate := errors.New("duplicate key")
	var dup calls
	err := insertAPIRows(ctx, func(context.Context) error { return duplicate },
		dup.step("purge", nil), dup.remove(nil), "sales")
	if !errors.Is(err, duplicate) || len(dup.order) != 0 {
		t.Fatalf("duplicate insert: err %v, steps %v; want no purge", err, dup.order)
	}

	boom := errors.New("clickhouse down")
	var failed calls
	err = insertAPIRows(ctx, func(context.Context) error { return nil },
		failed.step("purge", boom), failed.remove(nil), "sales")
	if !errors.Is(err, boom) {
		t.Fatalf("purge failure: err %v", err)
	}
	if len(failed.order) != 2 || failed.order[1] != "remove" {
		t.Fatalf("purge failure: steps %v, want the new row removed", failed.order)
	}

	var good calls
	err = insertAPIRows(ctx, func(context.Context) error { return nil },
		good.step("purge", nil), good.remove(nil), "sales")
	if err != nil || len(good.order) != 1 {
		t.Fatalf("success: err %v, steps %v; want purge only", err, good.order)
	}
}

func TestNewAPIRoutesNeedCredentials(t *testing.T) {
	s, _ := newTestServer(t)
	h := s.Routes()
	routes := []struct{ method, path string }{
		{http.MethodPut, "/api/apis/sales"},
		{http.MethodDelete, "/api/apis/sales"},
		{http.MethodGet, "/api/apis/sales/tokens"},
		{http.MethodDelete, "/api/apis/sales/tokens/1"},
	}
	for _, rt := range routes {
		if rec := serve(h, httptest.NewRequest(rt.method, rt.path, nil)); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s %s without credentials: got %d, want 401", rt.method, rt.path, rec.Code)
		}
	}
}

func TestNewAPIRoutesNeedHeaderForCookieWrites(t *testing.T) {
	s, _ := newTestServer(t)
	h := s.Routes()
	c := signIn(t, s)
	for _, path := range []string{"/api/apis/sales", "/api/apis/sales/tokens/1"} {
		req := httptest.NewRequest(http.MethodDelete, path, nil)
		req.AddCookie(c)
		if rec := serve(h, req); rec.Code != http.StatusForbidden {
			t.Errorf("DELETE %s with cookie and no header: got %d, want 403", path, rec.Code)
		}
	}
}

func TestRevokeTokenRejectsBadIDs(t *testing.T) {
	// A Server with no database: a valid id would reach the database and panic, so 404 here means the id was refused.
	s := &Server{}
	for _, id := range []string{"abc", "-1", "0"} {
		req := httptest.NewRequest(http.MethodDelete, "/api/apis/sales/tokens/"+id, nil)
		req.SetPathValue("slug", "sales")
		req.SetPathValue("id", id)
		rec := httptest.NewRecorder()
		s.revokeToken(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Errorf("id %q: got %d, want 404", id, rec.Code)
		}
	}
}
