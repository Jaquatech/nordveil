package main

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Jaquatech/nordveil/internal/schema"
	"github.com/Jaquatech/nordveil/internal/tags"
)

var anonFields = []schema.Field{{Name: "email", Type: "string"}, {Name: "name", Type: "string"}}

var anonNow = time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)

func anonDefOf(fields ...string) anonDef {
	return anonDef{API: "sales", Fields: fields, Bucket: "auto", TZ: "UTC"}
}

func statusOf(err error) int {
	var re *reportError
	if errors.As(err, &re) {
		return re.status
	}
	return 0
}

func TestAnonDefinitionValidation(t *testing.T) {
	many := func(n int) []string {
		out := make([]string, n)
		released := make([]schema.Field, n)
		for i := range out {
			out[i] = "f" + string(rune('a'+i/26)) + string(rune('a'+i%26))
			released[i] = schema.Field{Name: out[i], Type: "string"}
		}
		return out
	}
	bigAPI := func(n int) []schema.Field {
		var fs []schema.Field
		for _, name := range many(n) {
			fs = append(fs, schema.Field{Name: name, Type: "string"})
		}
		return fs
	}
	ptrStr := func(s string) *string { return &s }
	cases := []struct {
		name     string
		def      anonDef
		released []schema.Field
		ok       bool
		contains string
	}{
		{"valid", anonDefOf("email", "name"), anonFields, true, ""},
		{"unknown field", anonDefOf("nope"), anonFields, false, `"nope"`},
		{"case sensitive", anonDefOf("Email"), anonFields, false, `"Email"`},
		{"pseudo field is not declared", anonDefOf("$received"), anonFields, false, "$received"},
		{"no fields", anonDefOf(), anonFields, false, "fields"},
		{"20 fields", anonDefOf(many(20)...), bigAPI(21), true, ""},
		{"21 fields", anonDefOf(many(21)...), bigAPI(21), false, "fields"},
		{"duplicate", anonDefOf("email", "email"), anonFields, false, `"email"`},
		{"draft api", anonDefOf("email"), nil, false, "release"},
		{"bad bucket", func() anonDef { d := anonDefOf("email"); d.Bucket = "year"; return d }(), anonFields, false, "bucket"},
		{"bad tz", func() anonDef { d := anonDefOf("email"); d.TZ = "Mars/Base"; return d }(), anonFields, false, "tz"},
		{"tz Local", func() anonDef { d := anonDefOf("email"); d.TZ = "Local"; return d }(), anonFields, false, "tz"},
		{"follow", func() anonDef {
			d := anonDefOf("email")
			d.Range = &anonRange{}
			return d
		}(), anonFields, false, "range"},
		{"last and from", func() anonDef {
			d := anonDefOf("email")
			d.Range = &anonRange{Last: &lastDef{N: 1, Unit: "day"}, From: ptrStr("2026-01-01T00:00:00Z")}
			return d
		}(), anonFields, false, "range"},
		{"last bad unit", func() anonDef {
			d := anonDefOf("email")
			d.Range = &anonRange{Last: &lastDef{N: 1, Unit: "year"}}
			return d
		}(), anonFields, false, "range"},
		{"last zero", func() anonDef {
			d := anonDefOf("email")
			d.Range = &anonRange{Last: &lastDef{N: 0, Unit: "day"}}
			return d
		}(), anonFields, false, "range"},
		{"from not a time", func() anonDef {
			d := anonDefOf("email")
			d.Range = &anonRange{From: ptrStr("yesterday")}
			return d
		}(), anonFields, false, "range"},
		{"from after to", func() anonDef {
			d := anonDefOf("email")
			d.Range = &anonRange{From: ptrStr("2026-02-01T00:00:00Z"), To: ptrStr("2026-01-01T00:00:00Z")}
			return d
		}(), anonFields, false, "range"},
		{"fixed", func() anonDef {
			d := anonDefOf("email")
			d.Range = &anonRange{To: ptrStr("2026-01-01T00:00:00Z")}
			return d
		}(), anonFields, true, ""},
		{"last", func() anonDef {
			d := anonDefOf("email")
			d.Range = &anonRange{Last: &lastDef{N: 7, Unit: "day"}}
			return d
		}(), anonFields, true, ""},
	}
	for _, c := range cases {
		_, err := buildAnon(c.def, c.released, anonNow)
		if c.ok != (err == nil) {
			t.Errorf("%s: err = %v", c.name, err)
			continue
		}
		if err != nil {
			if statusOf(err) != http.StatusBadRequest || !strings.Contains(err.Error(), c.contains) {
				t.Errorf("%s: got %d %q, want 400 naming %q", c.name, statusOf(err), err, c.contains)
			}
		}
	}
}

func TestAnonUnknownAPIIsNotFound(t *testing.T) {
	s := &Server{}
	_, err := s.planAnon(context.Background(), anonDef{API: "Not A Slug!", Fields: []string{"email"}}, anonNow)
	if statusOf(err) != http.StatusNotFound {
		t.Errorf("got %v, want 404", err)
	}
}

func TestAnonResolvedRange(t *testing.T) {
	def := anonDefOf("email")
	def.Range = &anonRange{Last: &lastDef{N: 7, Unit: "day"}}
	p, err := buildAnon(def, anonFields, anonNow)
	if err != nil {
		t.Fatal(err)
	}
	rg := p.def.Range
	if rg.Last != nil || rg.From == nil || rg.To == nil {
		t.Fatalf("range not resolved: %+v", rg)
	}
	if *rg.To != "2026-12-06T12:00:00Z" || *rg.From != "2026-11-29T12:00:00Z" {
		t.Errorf("from %s to %s", *rg.From, *rg.To)
	}
	// All time: no from, to is the run time.
	def.Range = nil
	p, _ = buildAnon(def, anonFields, anonNow.Add(300*time.Millisecond))
	if p.def.Range.From != nil || *p.def.Range.To != "2026-12-06T12:00:00Z" {
		t.Errorf("all time resolved to %+v", p.def.Range)
	}
	// Running the resolved definition again gives the same bounds.
	again, err := buildAnon(p.def, anonFields, anonNow.Add(time.Hour))
	if err != nil || *again.def.Range.To != *p.def.Range.To {
		t.Errorf("rerun changed the range: %v", err)
	}
}

func TestAnonSQLUsesParameters(t *testing.T) {
	danger := "x') OR 1=1 --"
	released := append([]schema.Field{{Name: danger, Type: "string"}}, anonFields...)
	def := anonDefOf(danger, "email")
	def.TZ = "Europe/Helsinki"
	quote := "2026-01-01T00:00:00+02:00"
	def.Range = &anonRange{From: &quote}
	p, err := buildAnon(def, released, anonNow)
	if err != nil {
		t.Fatal(err)
	}
	sqls := []string{p.spanSQL(), p.seriesSQL("day")}
	list, count := p.recordsSQL(recordsFilter{status: "failed", field: danger, limit: 50})
	sqls = append(sqls, list, count)
	for _, sql := range sqls {
		for _, bad := range []string{danger, "OR 1=1", "Helsinki", "2026-01-01", "'sales'", "email"} {
			if strings.Contains(sql, bad) {
				t.Errorf("SQL holds %q: %s", bad, sql)
			}
		}
	}
	for k, v := range map[string]string{"danger": danger, "tz": "Europe/Helsinki", "api": "sales"} {
		found := false
		for name, got := range p.qb.values {
			if strings.HasPrefix(name, "param_") && got == v {
				found = true
			}
		}
		if !found {
			t.Errorf("%s is not a parameter", k)
		}
	}
	series := p.seriesSQL("day")
	for _, want := range []string{"multiIf(", "JSONExtractString", "countIf(st = 3)", tags.PlaceholderPattern, "max_execution_time"} {
		if want == "max_execution_time" {
			if p.params(series)["max_execution_time"] != "60" {
				t.Error("no 60 s limit")
			}
			continue
		}
		if !strings.Contains(series, want) {
			t.Errorf("series SQL lacks %q", want)
		}
	}
	if tags.PlaceholderPattern != `<[A-Z][A-Z0-9_]*_[0-9]+>` {
		t.Error("tag pattern changed")
	}
	if !strings.Contains(list, "c0 = 3") || !strings.Contains(list, "LIMIT 50 OFFSET 0") {
		t.Errorf("list query: %s", list)
	}
	if _, err := time.Parse(time.RFC3339, quote); err != nil {
		t.Fatal(err)
	}
}

func TestAnonTimeWithQuoteStaysAParameter(t *testing.T) {
	def := anonDefOf("email")
	to := "2026-01-01T00:00:00Z"
	def.Range = &anonRange{To: &to}
	p, _ := buildAnon(def, anonFields, anonNow)
	// A narrowing time cannot hold a quote (it is parsed first), and any time is a parameter anyway.
	if _, err := checkRecordsBody(recordsBody{Definition: def, Status: "ok", From: strPtr("2026-01-01T00:00:00Z'; DROP")}); err == nil {
		t.Error("quote in time accepted")
	}
	from := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	list, _ := p.recordsSQL(recordsFilter{status: "ok", from: &from, limit: 5})
	if strings.Contains(list, "2026-01-01") {
		t.Errorf("time inlined: %s", list)
	}
}

func strPtr(s string) *string { return &s }

// topColumns splits the outermost SELECT list of sql at depth-0 commas.
func topColumns(t *testing.T, sql string) []string {
	t.Helper()
	rest := strings.TrimPrefix(sql, "SELECT ")
	var cols []string
	depth, start := 0, 0
	for i := 0; i < len(rest); i++ {
		switch {
		case rest[i] == '(':
			depth++
		case rest[i] == ')':
			depth--
		case depth == 0 && rest[i] == ',':
			cols = append(cols, strings.TrimSpace(rest[start:i]))
			start = i + 1
		case depth == 0 && strings.HasPrefix(rest[i:], " FROM "):
			return append(cols, strings.TrimSpace(rest[start:i]))
		}
	}
	t.Fatalf("no FROM in %s", sql)
	return nil
}

// ClickHouse's JSONEachRow writes numbers as numbers, and the reader decodes every column as a string,
// so every top-level column must be text, and the buckets must be ordered as numbers.
func TestAnonSQLColumnsAreText(t *testing.T) {
	def := anonDefOf("email")
	def.TZ = "Europe/Helsinki"
	p, err := buildAnon(def, anonFields, anonNow)
	if err != nil {
		t.Fatal(err)
	}
	list, count := p.recordsSQL(recordsFilter{status: "failed", limit: 50})
	for name, sql := range map[string]string{"span": p.spanSQL(), "series": p.seriesSQL("day"), "list": list, "count": count} {
		cols := topColumns(t, sql)
		if len(cols) == 0 {
			t.Errorf("%s: no columns", name)
		}
		for _, c := range cols {
			if !strings.HasPrefix(c, "toString(") {
				t.Errorf("%s: column not wrapped in toString: %s", name, c)
			}
		}
	}
	series := p.seriesSQL("day")
	if strings.Contains(series, " AS bs") || strings.Contains(series, "GROUP BY b ") || strings.Contains(series, "ORDER BY b ") {
		t.Errorf("series orders by the text column: %s", series)
	}
	order := series[strings.Index(series, "ORDER BY "):]
	if !strings.HasPrefix(order, "ORDER BY toUnixTimestamp(") {
		t.Errorf("series is not ordered by the numeric bucket start: %s", order)
	}
}

func TestChooseBucket(t *testing.T) {
	first := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	cases := []struct {
		requested string
		span      time.Duration
		want      string
	}{
		{"auto", 47 * time.Hour, "hour"},
		{"auto", 48 * time.Hour, "hour"},
		{"auto", 49 * time.Hour, "day"},
		{"auto", 91 * 24 * time.Hour, "day"},
		{"auto", 93 * 24 * time.Hour, "week"},
		{"auto", 3 * 365 * 24 * time.Hour, "month"},
		{"", 24 * time.Hour, "hour"},
		{"hour", 30 * 24 * time.Hour, "day"},       // 721 hours: coarser
		{"hour", 399 * time.Hour, "hour"},          // 400 buckets fit
		{"hour", 401 * time.Hour, "day"},           // 402 do not
		{"day", 500 * 24 * time.Hour, "week"},      // 501 days
		{"day", 399 * 24 * time.Hour, "day"},       // 400 days
		{"hour", 3 * 365 * 24 * time.Hour, "week"}, // hour -> day (1096) -> week (157)
		{"week", 400 * 7 * 24 * time.Hour, "month"},
		{"month", 100 * 365 * 24 * time.Hour, "month"}, // nothing coarser
	}
	for _, c := range cases {
		if got := chooseBucket(c.requested, first, first.Add(c.span), time.UTC); got != c.want {
			t.Errorf("%s over %v: got %s, want %s", c.requested, c.span, got, c.want)
		}
	}
}

func TestBucketEndAndLabel(t *testing.T) {
	loc, _ := time.LoadLocation("Europe/Helsinki")
	// 2026-03-28 00:00 Helsinki is before the clock change on the 29th: the day after starts 23 hours later.
	start := time.Date(2026, 3, 28, 0, 0, 0, 0, loc)
	if end := bucketEnd(start, "day", loc); end.Sub(start) != 24*time.Hour {
		t.Errorf("day: %v", end.Sub(start))
	}
	start = time.Date(2026, 3, 29, 0, 0, 0, 0, loc)
	if end := bucketEnd(start, "day", loc); end.Sub(start) != 23*time.Hour {
		t.Errorf("day across the change: %v", end.Sub(start))
	}
	m := time.Date(2026, 1, 1, 0, 0, 0, 0, loc)
	if end := bucketEnd(m, "month", loc); end.Day() != 1 || end.Month() != time.February {
		t.Errorf("month: %v", end)
	}
	if bucketLabel(m, "month", loc) != "2026-01" || bucketLabel(m, "day", loc) != "2026-01-01" ||
		bucketLabel(m.Add(3*time.Hour), "hour", loc) != "2026-01-01 03:00" {
		t.Error("labels")
	}
}

func TestRecordsBodyValidation(t *testing.T) {
	def := anonDefOf("email", "name")
	n := func(v int) *int { return &v }
	cases := []struct {
		name string
		body recordsBody
		ok   bool
	}{
		{"valid", recordsBody{Definition: def, Status: "failed"}, true},
		{"valid field", recordsBody{Definition: def, Status: "partial", Field: "name", Limit: n(100), Offset: n(10000)}, true},
		{"bad status", recordsBody{Definition: def, Status: "bad"}, false},
		{"no status", recordsBody{Definition: def}, false},
		{"field not in definition", recordsBody{Definition: def, Status: "ok", Field: "other"}, false},
		{"limit 0", recordsBody{Definition: def, Status: "ok", Limit: n(0)}, false},
		{"limit 101", recordsBody{Definition: def, Status: "ok", Limit: n(101)}, false},
		{"offset -1", recordsBody{Definition: def, Status: "ok", Offset: n(-1)}, false},
		{"offset 10001", recordsBody{Definition: def, Status: "ok", Offset: n(10001)}, false},
		{"from not a time", recordsBody{Definition: def, Status: "ok", From: strPtr("x")}, false},
		{"from after to", recordsBody{Definition: def, Status: "ok", From: strPtr("2026-02-01T00:00:00Z"), To: strPtr("2026-01-01T00:00:00Z")}, false},
		{"from and to", recordsBody{Definition: def, Status: "ok", From: strPtr("2026-01-01T00:00:00Z"), To: strPtr("2026-02-01T00:00:00Z")}, true},
	}
	for _, c := range cases {
		f, err := checkRecordsBody(c.body)
		if c.ok != (err == nil) {
			t.Errorf("%s: err = %v", c.name, err)
		}
		if err != nil && statusOf(err) != http.StatusBadRequest {
			t.Errorf("%s: status %d", c.name, statusOf(err))
		}
		if c.ok && c.body.Limit == nil && f.limit != 50 {
			t.Errorf("%s: default limit %d", c.name, f.limit)
		}
	}
}

// fakeRuns is a store with a fixed number of saved results.
type fakeRuns struct {
	count int
	rows  []anonRunRow
}

func (f *fakeRuns) InsertRun(_ context.Context, row anonRunRow, max int) (int64, bool, error) {
	if f.count >= max {
		return 0, false, nil
	}
	f.count++
	f.rows = append(f.rows, row)
	return int64(f.count), true, nil
}

func fakeRun(_ context.Context, def anonDef) (anonResult, error) {
	return anonResult{Definition: def, Total: 3, Records: statusCounts{OK: 3}}, nil
}

func TestSaveRunGuards(t *testing.T) {
	to := "2026-12-01T00:00:00Z"
	good := savedRunBody{Name: "check", Definition: anonDefOf("email")}
	good.Definition.Range = &anonRange{To: &to}

	noRange := good
	noRange.Definition.Range = nil
	last := good
	last.Definition.Range = &anonRange{Last: &lastDef{N: 1, Unit: "day"}}
	noTo := good
	noTo.Definition.Range = &anonRange{From: &to}
	noName := good
	noName.Name = " "
	for name, in := range map[string]savedRunBody{"no range": noRange, "last": last, "no to": noTo, "no name": noName} {
		store := &fakeRuns{}
		if _, err := saveAnonRun(context.Background(), store, fakeRun, in); statusOf(err) != http.StatusBadRequest {
			t.Errorf("%s: got %v, want 400", name, err)
		}
		if len(store.rows) != 0 {
			t.Errorf("%s: stored", name)
		}
	}

	store := &fakeRuns{count: anonMaxRuns - 1}
	id, err := saveAnonRun(context.Background(), store, fakeRun, good)
	if err != nil || id != anonMaxRuns {
		t.Fatalf("500th: id %d err %v", id, err)
	}
	if string(store.rows[0].Result) == "" || strings.Contains(string(store.rows[0].Result), "email@") {
		t.Error("result not stored as counts")
	}
	if _, err := saveAnonRun(context.Background(), store, fakeRun, good); statusOf(err) != http.StatusConflict {
		t.Errorf("501st: got %v, want 409", err)
	}
}

func TestSaveRunRunsAgain(t *testing.T) {
	// The server's own counts are stored: the run function decides them, the body has no counts.
	to := "2026-12-01T00:00:00Z"
	in := savedRunBody{Name: "x", Definition: anonDefOf("email")}
	in.Definition.Range = &anonRange{To: &to}
	ran := false
	run := func(ctx context.Context, def anonDef) (anonResult, error) {
		ran = true
		return fakeRun(ctx, def)
	}
	if _, err := saveAnonRun(context.Background(), &fakeRuns{}, run, in); err != nil || !ran {
		t.Errorf("ran %v err %v", ran, err)
	}
}
