package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Jaquatech/nordveil/internal/schema"
)

var qualityNow = time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)

func TestPercent(t *testing.T) {
	if percent(1, 0) != nil || percent(0, -1) != nil {
		t.Fatal("percent of nothing must be nil")
	}
	cases := map[[2]int64]float64{{197, 200}: 98.5, {1, 3}: 33.3, {0, 5}: 0, {5, 5}: 100}
	for in, want := range cases {
		if got := percent(in[0], in[1]); got == nil || *got != want {
			t.Errorf("percent(%d, %d) = %v, want %v", in[0], in[1], got, want)
		}
	}
}

func TestParseDays(t *testing.T) {
	cases := map[string]int{"": 30, "1": 1, "7": 7, "30": 30, "365": 365, "0": 0}
	for in, want := range cases {
		if got, ok := parseDays(in); !ok || got != want {
			t.Errorf("parseDays(%q) = %d, %v; want %d", in, got, ok, want)
		}
	}
	for _, in := range []string{"2", "-1", "90", "abc", "1.5", " 7"} {
		if _, ok := parseDays(in); ok {
			t.Errorf("parseDays(%q) accepted", in)
		}
	}
}

func TestDeclaredArrayIsClickHouseArrayText(t *testing.T) {
	got := declaredArray([]schema.Field{{Name: "amount"}, {Name: "b_1"}})
	if got != "['amount','b_1']" {
		t.Fatalf("declaredArray = %s", got)
	}
}

// qualityFixture is a schema of two declared fields and four records. amount has one null and one value that is
// not a number; name is anonymized in two records.
func qualityFixture() ([]schema.Field, qualityTotals, []qualityRow) {
	declared := []schema.Field{
		{Name: "amount", Type: "decimal", Required: true},
		{Name: "name", Type: "string"},
	}
	totals := qualityTotals{Records: 4, Anonymized: 2}
	rows := []qualityRow{
		{Name: "amount", Present: 3, Nulls: 1, Checked: 2, BadNumber: 1},
		{Name: "name", Present: 4, Anonymized: 2, Checked: 2},
		{Name: "contact", Present: 1, PIIEmail: 1},
	}
	return declared, totals, rows
}

func TestBuildQualityScores(t *testing.T) {
	declared, totals, rows := qualityFixture()
	// One personal data match in the whole window: the privacy verdict is fail.
	got := buildQuality(declared, totals, rows, 1, qualityNow)
	// completeness: 6 of 8 declared cells are present and not null. validity: 3 of 4 checked values are valid.
	if got.Completeness == nil || *got.Completeness != 75 {
		t.Errorf("completeness = %v, want 75", got.Completeness)
	}
	if got.Validity == nil || *got.Validity != 75 {
		t.Errorf("validity = %v, want 75", got.Validity)
	}
	if got.Privacy != "fail" {
		t.Errorf("privacy = %s, want fail", got.Privacy)
	}
	if got.Records != 4 || got.AnonymizedRecords != 2 || got.Truncated {
		t.Errorf("records %d anonymized %d truncated %v", got.Records, got.AnonymizedRecords, got.Truncated)
	}
	amount, name, contact := got.Fields[0], got.Fields[1], got.Fields[2]
	if amount.Missing != 1 || amount.Invalid != 1 || amount.Nulls != 1 {
		t.Errorf("amount: %+v", amount)
	}
	if name.Anonymized != 2 || name.Invalid != 0 {
		t.Errorf("name: %+v", name)
	}
	if contact.Declared || contact.Missing != 0 || contact.PII.Email != 1 {
		t.Errorf("contact: %+v", contact)
	}
}

func TestBuildQualityNoData(t *testing.T) {
	declared, _, _ := qualityFixture()
	got := buildQuality(declared, qualityTotals{}, nil, 0, qualityNow)
	if got.Completeness != nil || got.Validity != nil || got.Privacy != "no data" {
		t.Fatalf("no records: %+v", got)
	}
	for _, f := range got.Fields {
		if !f.Declared || f.Present != 0 || f.Missing != 0 {
			t.Errorf("declared field with no records: %+v", f)
		}
	}
}

func TestBuildQualityNothingToCheck(t *testing.T) {
	declared, _, _ := qualityFixture()
	// Two records, every value null: completeness is 0, and validity has no value to measure.
	totals := qualityTotals{Records: 2}
	rows := []qualityRow{{Name: "amount", Present: 2, Nulls: 2}, {Name: "name", Present: 2, Nulls: 2}}
	got := buildQuality(declared, totals, rows, 0, qualityNow)
	if got.Completeness == nil || *got.Completeness != 0 {
		t.Errorf("completeness = %v, want 0", got.Completeness)
	}
	if got.Validity != nil {
		t.Errorf("validity = %v, want nil", *got.Validity)
	}
	if got.Privacy != "pass" {
		t.Errorf("privacy = %s, want pass", got.Privacy)
	}
}

func TestBuildQualityDeclaredFieldNeverSeen(t *testing.T) {
	declared := []schema.Field{{Name: "ghost", Type: "integer", Required: true}}
	got := buildQuality(declared, qualityTotals{Records: 3}, nil, 0, qualityNow)
	f := got.Fields[0]
	if !f.Declared || f.Present != 0 || f.Missing != 3 || !f.Required || f.Type != "integer" {
		t.Fatalf("ghost: %+v", f)
	}
	if got.Completeness == nil || *got.Completeness != 0 {
		t.Errorf("completeness = %v, want 0", got.Completeness)
	}
}

func TestInvalidCountsByType(t *testing.T) {
	r := qualityRow{BadNumber: 1, BadInteger: 2, BadBoolean: 3, BadString: 4, BadDatetime: 5}
	want := map[string]int64{"number": 1, "decimal": 1, "integer": 2, "boolean": 3, "string": 4, "datetime": 5}
	for typ, n := range want {
		if got := r.invalid(typ); got != n {
			t.Errorf("invalid(%s) = %d, want %d", typ, got, n)
		}
	}
}

func TestBuildQualityTruncatesToDeclaredFirst(t *testing.T) {
	declared := []schema.Field{{Name: "amount", Type: "decimal"}}
	rows := []qualityRow{{Name: "amount", Present: 5}}
	for i := 0; i < maxQualityFields; i++ {
		rows = append(rows, qualityRow{Name: fmt.Sprintf("extra%03d", i), Present: 1})
	}
	got := buildQuality(declared, qualityTotals{Records: 5}, rows, 0, qualityNow)
	if !got.Truncated || len(got.Fields) != maxQualityFields {
		t.Fatalf("truncated %v, %d fields", got.Truncated, len(got.Fields))
	}
	if !got.Fields[0].Declared || got.Fields[0].Name != "amount" {
		t.Errorf("declared field is not first: %+v", got.Fields[0])
	}
}

func TestBuildQualityPrivacyCountsFieldsPastTheList(t *testing.T) {
	declared := []schema.Field{{Name: "amount", Type: "decimal"}}
	rows := []qualityRow{{Name: "amount", Present: 5, Checked: 5}}
	// More field names than the list holds; none of the listed rows carries personal data.
	for i := 0; i < maxQualityFields+50; i++ {
		rows = append(rows, qualityRow{Name: fmt.Sprintf("extra%03d", i), Present: 1, Checked: 1})
	}
	// The personal data match is in a field past the limit: only the whole-window count sees it.
	got := buildQuality(declared, qualityTotals{Records: 5}, rows, 1, qualityNow)
	if !got.Truncated || got.Privacy != "fail" {
		t.Errorf("truncated %v, privacy %s; want truncated and fail", got.Truncated, got.Privacy)
	}
	if clean := buildQuality(declared, qualityTotals{Records: 5}, rows, 0, qualityNow); clean.Privacy != "pass" {
		t.Errorf("privacy = %s, want pass without a match", clean.Privacy)
	}
}

func TestBuildQualityValidityDenominator(t *testing.T) {
	declared := []schema.Field{{Name: "amount", Type: "decimal", Required: true}}
	cases := []struct {
		name string
		row  qualityRow
		want float64
	}{
		// Four records: one null and tagged, three valid. The null-and-tagged value counts once, not twice.
		{"null and tagged among valid values", qualityRow{Name: "amount", Present: 4, Nulls: 1, Anonymized: 1, Checked: 3}, 100},
		// Four records: one null and tagged, two valid, one not a number: 2 of 3 scored values are valid.
		{"null and tagged next to an invalid value", qualityRow{Name: "amount", Present: 4, Nulls: 1, Anonymized: 1,
			Checked: 3, BadNumber: 1}, 66.7},
	}
	for _, c := range cases {
		got := buildQuality(declared, qualityTotals{Records: 4, Anonymized: 1}, []qualityRow{c.row}, 0, qualityNow)
		if got.Validity == nil || *got.Validity != c.want {
			t.Errorf("%s: validity = %v, want %v", c.name, got.Validity, c.want)
		}
	}
}

// Every field of the report, nested or not, carries a count, a flag, a time, a percentage, or a name, type or
// privacy word. Nothing in the response type can hold a record value.
func TestQualityReportHasNoValueFields(t *testing.T) {
	// The string fields that may exist: a field name, a field type, and the privacy verdict word.
	allowedStrings := map[string]bool{"Name": true, "Type": true, "Privacy": true}
	var walk func(reflect.Type, string)
	walk = func(typ reflect.Type, path string) {
		switch typ.Kind() {
		case reflect.Struct:
			if typ == reflect.TypeOf(time.Time{}) {
				return
			}
			for i := 0; i < typ.NumField(); i++ {
				f := typ.Field(i)
				walk(f.Type, path+"."+f.Name)
			}
		case reflect.Slice:
			walk(typ.Elem(), path+"[]")
		case reflect.Pointer:
			if typ.Elem().Kind() != reflect.Float64 {
				t.Errorf("%s: pointer to %s", path, typ.Elem())
			}
		case reflect.String:
			if name := path[strings.LastIndex(path, ".")+1:]; !allowedStrings[name] {
				t.Errorf("%s: string field could carry a value", path)
			}
		case reflect.Int64, reflect.Bool:
		default:
			t.Errorf("%s: unexpected kind %s", path, typ.Kind())
		}
	}
	walk(reflect.TypeOf(qualityReport{}), "qualityReport")
}

func TestQualityRejectsBadDaysBeforeAnyQuery(t *testing.T) {
	// The server has no database: a bad days value must answer before one is needed.
	req := httptest.NewRequest(http.MethodGet, "/api/apis/sales/quality?days=2", nil)
	rec := httptest.NewRecorder()
	(&Server{}).quality(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status %d, want 400", rec.Code)
	}
}
