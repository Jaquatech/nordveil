package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Jaquatech/nordveil/internal/schema"
)

func intp(n int) *int { return &n }

// salesFields are the released fields of the test API. note is not reportable.
var salesFields = []schema.Field{
	{Name: "office", Type: "string", Reportable: true},
	{Name: "amount", Type: "decimal", Reportable: true, Decimals: intp(2)},
	{Name: "qty", Type: "integer", Reportable: true},
	{Name: "score", Type: "number", Reportable: true},
	{Name: "paid", Type: "boolean", Reportable: true},
	{Name: "date", Type: "datetime", Reportable: true},
	{Name: "customerEmail", Type: "string", Reportable: true},
	{Name: "note", Type: "string", Reportable: false},
}

// countDef is a valid definition: a count of all records of the sales API.
func countDef() reportDef {
	return reportDef{API: "sales", Measure: measureDef{Op: "count"}, Chart: "table"}
}

func TestBuildReportRejectsBadDefinitions(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*reportDef)
	}{
		{"unknown field", func(d *reportDef) { d.GroupBy = &groupDef{Field: "nope"} }},
		{"non-reportable field", func(d *reportDef) { d.GroupBy = &groupDef{Field: "note"} }},
		{"unknown op", func(d *reportDef) { d.Measure = measureDef{Op: "median", Field: "amount"} }},
		{"count with a field", func(d *reportDef) { d.Measure.Field = "amount" }},
		{"sum without a field", func(d *reportDef) { d.Measure = measureDef{Op: "sum"} }},
		{"sum of text", func(d *reportDef) { d.Measure = measureDef{Op: "sum", Field: "office"} }},
		{"sum of a time", func(d *reportDef) { d.Measure = measureDef{Op: "sum", Field: "$received"} }},
		{"datetime group without bucket", func(d *reportDef) { d.GroupBy = &groupDef{Field: "date"} }},
		{"unknown bucket", func(d *reportDef) { d.GroupBy = &groupDef{Field: "date", Bucket: "quarter"} }},
		{"bucket on text", func(d *reportDef) { d.GroupBy = &groupDef{Field: "office", Bucket: "day"} }},
		{"unknown time zone", func(d *reportDef) { d.TZ = "Mars/Base" }},
		{"local time zone", func(d *reportDef) { d.TZ = "Local" }},
		{"unknown chart", func(d *reportDef) { d.Chart = "pie" }},
		{"no chart", func(d *reportDef) { d.Chart = "" }},
		{"too many filters", func(d *reportDef) {
			for i := 0; i < 11; i++ {
				d.Filters = append(d.Filters, filterDef{Field: "office", Op: "eq", Values: []string{"x"}})
			}
		}},
		{"gte on text", func(d *reportDef) {
			d.Filters = []filterDef{{Field: "office", Op: "gte", Values: []string{"x"}}}
		}},
		{"eq on a time", func(d *reportDef) {
			d.Filters = []filterDef{{Field: "$received", Op: "eq", Values: []string{"2026-01-01T00:00:00Z"}}}
		}},
		{"unknown op", func(d *reportDef) {
			d.Filters = []filterDef{{Field: "office", Op: "like", Values: []string{"x"}}}
		}},
		{"in with no values", func(d *reportDef) {
			d.Filters = []filterDef{{Field: "office", Op: "in"}}
		}},
		{"in with 51 values", func(d *reportDef) {
			vals := make([]string, 51)
			for i := range vals {
				vals[i] = "x"
			}
			d.Filters = []filterDef{{Field: "office", Op: "in", Values: vals}}
		}},
		{"eq with two values", func(d *reportDef) {
			d.Filters = []filterDef{{Field: "office", Op: "eq", Values: []string{"a", "b"}}}
		}},
		{"eq with no value", func(d *reportDef) {
			d.Filters = []filterDef{{Field: "office", Op: "eq"}}
		}},
		{"number value not a number", func(d *reportDef) {
			d.Filters = []filterDef{{Field: "amount", Op: "gte", Values: []string{"ten"}}}
		}},
		{"number value hex", func(d *reportDef) {
			d.Filters = []filterDef{{Field: "amount", Op: "gte", Values: []string{"0x1p-2"}}}
		}},
		{"number value nan", func(d *reportDef) {
			d.Filters = []filterDef{{Field: "score", Op: "eq", Values: []string{"NaN"}}}
		}},
		{"integer value with a point", func(d *reportDef) {
			d.Filters = []filterDef{{Field: "qty", Op: "eq", Values: []string{"1.5"}}}
		}},
		{"boolean value not true or false", func(d *reportDef) {
			d.Filters = []filterDef{{Field: "paid", Op: "eq", Values: []string{"yes"}}}
		}},
		{"datetime value not RFC 3339", func(d *reportDef) {
			d.Filters = []filterDef{{Field: "date", Op: "gte", Values: []string{"yesterday"}}}
		}},
		{"range on text", func(d *reportDef) {
			d.Range = &rangeDef{Field: "office"}
		}},
		{"range bound not RFC 3339", func(d *reportDef) {
			from := "2000-01-01"
			d.Range = &rangeDef{Field: "$received", From: &from}
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			def := countDef()
			c.mutate(&def)
			if _, err := buildReport(def, salesFields); err == nil {
				t.Fatal("accepted, want an error")
			}
		})
	}
}

func TestBuildReportRefusesDraftAPI(t *testing.T) {
	if _, err := buildReport(countDef(), nil); err == nil {
		t.Fatal("draft API accepted")
	}
}

func TestBuildReportAcceptsValidDefinition(t *testing.T) {
	def := reportDef{
		API:     "sales",
		TZ:      "Europe/Helsinki",
		Measure: measureDef{Op: "sum", Field: "amount"},
		GroupBy: &groupDef{Field: "office"},
		Filters: []filterDef{
			{Field: "office", Op: "in", Values: []string{"Oulu", "Turku"}},
			{Field: "amount", Op: "gte", Values: []string{"15"}},
			{Field: "paid", Op: "eq", Values: []string{"true"}},
		},
		Range: &rangeDef{Field: "$received", From: strp("2000-01-01T00:00:00Z")},
		Chart: "bar",
	}
	p, err := buildReport(def, salesFields)
	if err != nil {
		t.Fatal(err)
	}
	if p.rows == "" || p.total == "" || p.sample == "" {
		t.Fatal("missing query text")
	}
	if p.decimals == nil || *p.decimals != 2 {
		t.Fatalf("decimals %v, want 2", p.decimals)
	}
}

// Field names and filter values reach ClickHouse only as parameters, even when they hold quotes.
func TestBuildReportKeepsValuesOutOfSQL(t *testing.T) {
	def := reportDef{
		API:     "sales",
		Measure: measureDef{Op: "sum", Field: "amount"},
		GroupBy: &groupDef{Field: "customerEmail"},
		Filters: []filterDef{{Field: "office", Op: "eq", Values: []string{"O'Brien; DROP TABLE records"}}},
		Chart:   "table",
	}
	p, err := buildReport(def, salesFields)
	if err != nil {
		t.Fatal(err)
	}
	for _, sql := range []string{p.total, p.rows, p.sample} {
		for _, secret := range []string{"O'Brien", "DROP", "amount", "office", "customerEmail"} {
			if strings.Contains(sql, secret) {
				t.Errorf("SQL contains %q: %s", secret, sql)
			}
		}
	}
	found := map[string]bool{}
	for _, v := range p.params {
		found[v] = true
	}
	for _, want := range []string{"O'Brien; DROP TABLE records", "amount", "office", "customerEmail", "sales"} {
		if !found[want] {
			t.Errorf("parameter %q missing", want)
		}
	}
}

func TestDecimalMeasureRoundsPerValue(t *testing.T) {
	def := reportDef{API: "sales", Measure: measureDef{Op: "avg", Field: "amount"}, Chart: "number"}
	p, err := buildReport(def, salesFields)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(p.total, "round(") {
		t.Fatalf("decimal measure not rounded: %s", p.total)
	}
}

func TestTimeBucketSQL(t *testing.T) {
	cases := map[string]string{
		"day":   "formatDateTime(d, '%Y-%m-%d'",
		"month": "toStartOfMonth(d,",
		"week":  "toStartOfWeek(d, 1,",
		"year":  "toStartOfYear(d,",
	}
	for bucket, want := range cases {
		def := countDef()
		def.GroupBy = &groupDef{Field: "$received", Bucket: bucket}
		p, err := buildReport(def, salesFields)
		if err != nil {
			t.Fatalf("%s: %v", bucket, err)
		}
		if !strings.Contains(p.rows, want) {
			t.Errorf("%s: rows SQL lacks %q: %s", bucket, want, p.rows)
		}
		if !strings.Contains(p.rows, "ORDER BY key ASC") {
			t.Errorf("%s: time buckets not ascending: %s", bucket, p.rows)
		}
	}
}

func TestCountWithoutGroupHasNoRows(t *testing.T) {
	p, err := buildReport(countDef(), salesFields)
	if err != nil {
		t.Fatal(err)
	}
	if p.rows != "" {
		t.Fatalf("rows query without groupBy: %s", p.rows)
	}
}

func TestFormatDecimal(t *testing.T) {
	cases := []struct {
		in   string
		n    int
		want string
	}{
		{"216.710000000000", 2, "216.71"},
		{"10.000000000000", 2, "10.00"},
		{"0.005", 2, "0.01"},
		{"-1.5", 0, "-2"},
	}
	for _, c := range cases {
		got, err := formatDecimal(c.in, c.n)
		if err != nil || got != c.want {
			t.Errorf("formatDecimal(%q, %d) = %q, %v; want %q", c.in, c.n, got, err, c.want)
		}
	}
	if _, err := formatDecimal("nope", 2); err == nil {
		t.Error("non-number accepted")
	}
}

func strp(s string) *string { return &s }

func TestParamsForSendsOnlyNamedParameters(t *testing.T) {
	all := map[string]string{"param_p0": "sales", "param_p1": "amount", "param_p10": "UTC"}
	got := paramsFor("WHERE api_slug = {p0:String}", all)
	if len(got) != 2 || got["param_p0"] != "sales" || got["max_execution_time"] != "20" {
		t.Fatalf("got %v", got)
	}
	if _, ok := got["param_p1"]; ok {
		t.Fatal("unnamed parameter sent")
	}
}

func TestSampleLeavesOutTaggedValues(t *testing.T) {
	values, err := sampleValues(`{"office":"Oulu","customerEmail":"<EMAIL_1>","qty":3,"paid":true,"note":"x"}`,
		[]string{"customerEmail"}, []string{"office", "customerEmail", "qty", "paid"})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"office": "Oulu", "qty": "3", "paid": "true"}
	if len(values) != len(want) {
		t.Fatalf("values %v, want %v", values, want)
	}
	for k, v := range want {
		if values[k] != v {
			t.Errorf("%s = %q, want %q", k, values[k], v)
		}
	}
}

func TestReportRoutesNeedCredentials(t *testing.T) {
	s, _ := newTestServer(t)
	h := s.Routes()
	routes := []struct{ method, path string }{
		{http.MethodPost, "/api/reports/query"},
		{http.MethodGet, "/api/reports"},
		{http.MethodPost, "/api/reports"},
		{http.MethodPut, "/api/reports/1"},
		{http.MethodDelete, "/api/reports/1"},
	}
	for _, rt := range routes {
		if rec := serve(h, httptest.NewRequest(rt.method, rt.path, nil)); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s %s without credentials: got %d, want 401", rt.method, rt.path, rec.Code)
		}
	}
}

func TestReportWritesNeedHeaderForCookie(t *testing.T) {
	s, _ := newTestServer(t)
	h := s.Routes()
	c := signIn(t, s)
	routes := []struct{ method, path string }{
		{http.MethodPost, "/api/reports/query"},
		{http.MethodPost, "/api/reports"},
		{http.MethodPut, "/api/reports/1"},
		{http.MethodDelete, "/api/reports/1"},
	}
	for _, rt := range routes {
		req := httptest.NewRequest(rt.method, rt.path, nil)
		req.AddCookie(c)
		if rec := serve(h, req); rec.Code != http.StatusForbidden {
			t.Errorf("%s %s with cookie and no header: got %d, want 403", rt.method, rt.path, rec.Code)
		}
	}
}

func TestBuildReportAllowsDonutChart(t *testing.T) {
	def := countDef()
	def.Chart = "donut"
	def.GroupBy = &groupDef{Field: "office"}
	if _, err := buildReport(def, salesFields); err != nil {
		t.Fatalf("donut chart refused: %v", err)
	}
}

func TestApplyRunBucketOverride(t *testing.T) {
	timeDef := countDef()
	timeDef.GroupBy = &groupDef{Field: "date", Bucket: "day"}
	got, err := applyRun(timeDef, strings.NewReader(`{"bucket":"week"}`))
	if err != nil {
		t.Fatalf("valid bucket override failed: %v", err)
	}
	if got.GroupBy == nil || got.GroupBy.Bucket != "week" {
		t.Fatalf("bucket = %+v, want week", got.GroupBy)
	}
	if _, err := applyRun(countDef(), strings.NewReader(`{"bucket":"week"}`)); err == nil {
		t.Fatal("ungrouped report accepted bucket override")
	}
	textDef := countDef()
	textDef.GroupBy = &groupDef{Field: "office"}
	if _, err := applyRun(textDef, strings.NewReader(`{"bucket":"week"}`)); err == nil {
		t.Fatal("text-grouped report accepted bucket override")
	}
}

func TestBuildReportGroupValidation(t *testing.T) {
	def := countDef()
	def.Group = "Finance"
	if _, err := buildReport(def, salesFields); err != nil {
		t.Fatalf("valid group refused: %v", err)
	}
	def.Group = strings.Repeat("a", 101)
	if _, err := buildReport(def, salesFields); err == nil {
		t.Fatal("group > 100 chars accepted")
	}
	def.Group = "bad\x00group"
	if _, err := buildReport(def, salesFields); err == nil {
		t.Fatal("group with NUL rune accepted")
	}
}
