package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/Jaquatech/nordveil/internal/schema"
)

func feedTestFields() []schema.Field {
	d2 := 2
	return []schema.Field{
		{Name: "order_id", Type: "string", Required: true, Reportable: false},
		{Name: "order_date", Type: "datetime", Required: true, Reportable: true},
		{Name: "office", Type: "string", Required: true, Reportable: true},
		{Name: "amount", Type: "decimal", Required: true, Reportable: true, Decimals: &d2},
		{Name: "customer_email", Type: "string", Required: false, Reportable: false},
		{Name: "iban", Type: "string", Required: false, Reportable: false},
		{Name: "description", Type: "string", Required: false, Reportable: false},
	}
}

func TestExtractFeedItemMaskedAndSummary(t *testing.T) {
	raw := `{"order_id":"SO-1","order_date":"2026-12-07T10:15:00+02:00","office":"Helsinki","amount":1249.5,"customer_email":"<EMAIL_1>","iban":"<IBAN_1>"}`
	item, err := extractFeedItem(raw, "sales-data-api", "Sales data-api", "2026-12-07T08:15:00Z", feedTestFields(), false)
	if err != nil {
		t.Fatal(err)
	}
	wantTags := []string{"<EMAIL_1>", "<IBAN_1>"}
	if !reflect.DeepEqual(item.Tags, wantTags) {
		t.Fatalf("tags = %v, want %v", item.Tags, wantTags)
	}
	wantSummary := []feedField{
		{Name: "office", Value: "Helsinki"},
		{Name: "amount", Value: "1249.50"},
	}
	if !reflect.DeepEqual(item.Summary, wantSummary) {
		t.Fatalf("summary = %+v, want %+v", item.Summary, wantSummary)
	}
}

func TestExtractFeedItemNeverLeaksUnmaskedData(t *testing.T) {
	raw := `{"order_id":"SO-2","office":"Oulu","amount":10,"customer_email":"secret.person@example.com","ssn":"010190-123A"}`
	item, err := extractFeedItem(raw, "sales-data-api", "Sales data-api", "2026-12-07T08:15:00Z", feedTestFields(), false)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(item)
	encoded := string(b)
	for _, secret := range []string{"secret.person", "010190", "SO-2"} {
		if strings.Contains(encoded, secret) {
			t.Errorf("feed item leaked %q: %s", secret, encoded)
		}
	}
	if len(item.Tags) != 0 {
		t.Errorf("expected no tags, got %v", item.Tags)
	}
}

func TestExtractFeedItemPartialProseExtractsTagsOnly(t *testing.T) {
	raw := `{"office":"Tampere","amount":50,"description":"VPN fails from <IPV4_1>, call liisa@example.com"}`
	item, err := extractFeedItem(raw, "ticket-data-api", "Ticket data-api", "2026-12-07T08:15:00Z", feedTestFields(), false)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(item.Tags, []string{"<IPV4_1>"}) {
		t.Fatalf("tags = %v, want [<IPV4_1>]", item.Tags)
	}
	b, _ := json.Marshal(item)
	if strings.Contains(string(b), "VPN") || strings.Contains(string(b), "liisa@example.com") {
		t.Fatalf("prose leaked into feed item: %s", string(b))
	}
}

func TestExtractFeedItemViewerGetsEmptySummary(t *testing.T) {
	raw := `{"office":"Helsinki","amount":1249.5,"customer_email":"<EMAIL_1>","iban":"<IBAN_1>"}`
	item, err := extractFeedItem(raw, "sales-data-api", "Sales data-api", "2026-12-07T08:15:00Z", feedTestFields(), true)
	if err != nil {
		t.Fatal(err)
	}
	if len(item.Summary) != 0 {
		t.Fatalf("viewer received summary values: %+v", item.Summary)
	}
	wantTags := []string{"<EMAIL_1>", "<IBAN_1>"}
	if !reflect.DeepEqual(item.Tags, wantTags) {
		t.Fatalf("viewer tags = %v, want %v", item.Tags, wantTags)
	}
}

func TestDashboardFeedNeedsCredentials(t *testing.T) {
	s, _ := newTestServer(t)
	h := s.Routes()
	if rec := serve(h, httptest.NewRequest(http.MethodPost, "/api/dashboards/feed", nil)); rec.Code != http.StatusUnauthorized {
		t.Fatalf("got %d, want 401", rec.Code)
	}
}
