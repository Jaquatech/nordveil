package main

import (
	"context"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Jaquatech/nordveil/internal/schema"
)

var dqReleased = []schema.Field{
	{Name: "amount", Type: "decimal", Required: true},
	{Name: "order_id", Type: "string", Required: true},
	{Name: "channel", Type: "string", Reportable: true},
	{Name: "order_date", Type: "datetime"},
	{Name: "qty", Type: "integer"},
	{Name: "paid", Type: "boolean"},
}

func fp(v float64) *float64 { return &v }
func ip(v int) *int         { return &v }

// dqExample is the definition of the task.
func dqExample() dqDef {
	return dqDef{API: "sales-data-api", Rules: map[string]dqRule{
		"amount":     {Required: true, Type: true, Min: fp(0), Max: fp(100000)},
		"order_id":   {Required: true, Unique: true, Pattern: strPtr("^ORD-[0-9]+$"), MinLength: ip(3), MaxLength: ip(40)},
		"channel":    {Allowed: []string{"web", "store"}},
		"order_date": {Type: true, NotFuture: true, NotBefore: strPtr("2020-01-01T00:00:00Z")},
	}}
}

func dqWith(field string, r dqRule) dqDef {
	return dqDef{API: "sales-data-api", Rules: map[string]dqRule{field: r}}
}

func TestDQDefinitionValidation(t *testing.T) {
	many := func(n int) (dqDef, []schema.Field) {
		d := dqDef{API: "x", Rules: map[string]dqRule{}}
		var fs []schema.Field
		for i := range n {
			name := "f" + string(rune('a'+i/26)) + string(rune('a'+i%26))
			d.Rules[name] = dqRule{Required: true}
			fs = append(fs, schema.Field{Name: name, Type: "string"})
		}
		return d, fs
	}
	d30, f30 := many(30)
	d31, f31 := many(31)
	bad := func(mod func(d *dqDef)) dqDef { d := dqExample(); mod(&d); return d }
	cases := []struct {
		name     string
		def      dqDef
		released []schema.Field
		ok       bool
		contains string
	}{
		{"example", dqExample(), dqReleased, true, ""},
		{"30 rules", d30, f30, true, ""},
		{"31 rules", d31, f31, false, "rules"},
		{"no rules", dqDef{API: "x"}, dqReleased, false, "rules"},
		{"draft api", dqExample(), nil, false, "release"},
		{"unknown field", dqWith("nope", dqRule{Required: true}), dqReleased, false, `"nope"`},
		{"pseudo field", dqWith("$received", dqRule{Required: true}), dqReleased, false, "$received"},
		{"empty rule", dqWith("amount", dqRule{}), dqReleased, false, `"amount"`},
		{"required false only", dqWith("amount", dqRule{Required: false}), dqReleased, false, `"amount"`},
		{"min on string", dqWith("order_id", dqRule{Min: fp(1)}), dqReleased, false, `"order_id"`},
		{"max on boolean", dqWith("paid", dqRule{Max: fp(1)}), dqReleased, false, `"paid"`},
		{"min on integer", dqWith("qty", dqRule{Min: fp(1)}), dqReleased, true, ""},
		{"min above max", dqWith("amount", dqRule{Min: fp(5), Max: fp(1)}), dqReleased, false, `"amount"`},
		{"min equals max", dqWith("amount", dqRule{Min: fp(5), Max: fp(5)}), dqReleased, true, ""},
		{"minLength on number", dqWith("amount", dqRule{MinLength: ip(1)}), dqReleased, false, `"amount"`},
		{"maxLength on datetime", dqWith("order_date", dqRule{MaxLength: ip(1)}), dqReleased, false, `"order_date"`},
		{"pattern on integer", dqWith("qty", dqRule{Pattern: strPtr("a")}), dqReleased, false, `"qty"`},
		{"allowed on integer", dqWith("qty", dqRule{Allowed: []string{"1"}}), dqReleased, false, `"qty"`},
		{"minLength above maxLength", dqWith("order_id", dqRule{MinLength: ip(5), MaxLength: ip(4)}), dqReleased, false, `"order_id"`},
		{"negative minLength", dqWith("order_id", dqRule{MinLength: ip(-1)}), dqReleased, false, `"order_id"`},
		{"bad pattern", dqWith("order_id", dqRule{Pattern: strPtr("(")}), dqReleased, false, `"order_id"`},
		{"lookahead is not RE2", dqWith("order_id", dqRule{Pattern: strPtr("(?=a)a")}), dqReleased, false, `"order_id"`},
		{"pattern 200", dqWith("order_id", dqRule{Pattern: strPtr(strings.Repeat("a", 200))}), dqReleased, true, ""},
		{"pattern 201", dqWith("order_id", dqRule{Pattern: strPtr(strings.Repeat("a", 201))}), dqReleased, false, `"order_id"`},
		{"allowed empty", dqWith("channel", dqRule{Allowed: []string{}}), dqReleased, false, `"channel"`},
		{"allowed 50", dqWith("channel", dqRule{Allowed: seq(50, 5)}), dqReleased, true, ""},
		{"allowed 51", dqWith("channel", dqRule{Allowed: seq(51, 5)}), dqReleased, false, `"channel"`},
		{"allowed value 100", dqWith("channel", dqRule{Allowed: []string{strings.Repeat("é", 100)}}), dqReleased, true, ""},
		{"allowed value 101", dqWith("channel", dqRule{Allowed: []string{strings.Repeat("é", 101)}}), dqReleased, false, `"channel"`},
		{"notFuture on string", dqWith("order_id", dqRule{NotFuture: true}), dqReleased, false, `"order_id"`},
		{"notBefore on integer", dqWith("qty", dqRule{NotBefore: strPtr("2020-01-01T00:00:00Z")}), dqReleased, false, `"qty"`},
		{"notBefore not a time", dqWith("order_date", dqRule{NotBefore: strPtr("2020-01-01")}), dqReleased, false, `"order_date"`},
		{"unique on decimal", dqWith("amount", dqRule{Unique: true}), dqReleased, false, `"amount"`},
		{"unique on datetime", dqWith("order_date", dqRule{Unique: true}), dqReleased, false, `"order_date"`},
		{"unique on integer", dqWith("qty", dqRule{Unique: true}), dqReleased, true, ""},
		{"unique on 4 fields", dqDef{API: "x", Rules: map[string]dqRule{"a": {Unique: true}, "b": {Unique: true},
			"c": {Unique: true}, "d": {Unique: true}}}, []schema.Field{{Name: "a", Type: "string"}, {Name: "b", Type: "string"},
			{Name: "c", Type: "string"}, {Name: "d", Type: "integer"}}, false, "unique"},
		{"unique on 3 fields", dqDef{API: "x", Rules: map[string]dqRule{"a": {Unique: true}, "b": {Unique: true},
			"c": {Unique: true}}}, []schema.Field{{Name: "a", Type: "string"}, {Name: "b", Type: "string"},
			{Name: "c", Type: "string"}}, true, ""},
		{"bad bucket", bad(func(d *dqDef) { d.Bucket = "year" }), dqReleased, false, "bucket"},
		{"bad tz", bad(func(d *dqDef) { d.TZ = "Mars/Base" }), dqReleased, false, "tz"},
		{"tz Local", bad(func(d *dqDef) { d.TZ = "Local" }), dqReleased, false, "tz"},
		{"empty range", bad(func(d *dqDef) { d.Range = &anonRange{} }), dqReleased, false, "range"},
		{"last and from", bad(func(d *dqDef) {
			d.Range = &anonRange{Last: &lastDef{N: 1, Unit: "day"}, From: strPtr("2026-01-01T00:00:00Z")}
		}), dqReleased, false, "range"},
		{"last", bad(func(d *dqDef) { d.Range = &anonRange{Last: &lastDef{N: 7, Unit: "day"}} }), dqReleased, true, ""},
	}
	for _, c := range cases {
		_, err := buildDQ(c.def, c.released, anonNow)
		if c.ok != (err == nil) {
			t.Errorf("%s: err = %v", c.name, err)
			continue
		}
		if err != nil && (statusOf(err) != http.StatusBadRequest || !strings.Contains(err.Error(), c.contains)) {
			t.Errorf("%s: got %d %q, want 400 naming %q", c.name, statusOf(err), err, c.contains)
		}
	}
}

func seq(n, width int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = strings.Repeat("v", width) + string(rune('A'+i/26)) + string(rune('a'+i%26))
	}
	return out
}

func TestDQUnknownAPIIsNotFound(t *testing.T) {
	s := &Server{}
	_, err := s.planDQ(context.Background(), dqDef{API: "Not A Slug!", Rules: dqExample().Rules}, anonNow)
	if statusOf(err) != http.StatusNotFound {
		t.Errorf("got %v, want 404", err)
	}
}

func TestDQResolvedDefinition(t *testing.T) {
	def := dqExample()
	def.Range = &anonRange{Last: &lastDef{N: 7, Unit: "day"}}
	def.Rules["channel"] = dqRule{Allowed: []string{"web", "web", "store"}}
	p, err := buildDQ(def, dqReleased, anonNow)
	if err != nil {
		t.Fatal(err)
	}
	rg := p.def.Range
	if rg.Last != nil || rg.From == nil || rg.To == nil || *rg.To != "2026-12-06T12:00:00Z" {
		t.Fatalf("range not resolved: %+v", rg)
	}
	if p.def.Bucket != "auto" || p.def.TZ != "UTC" {
		t.Errorf("defaults: %q %q", p.def.Bucket, p.def.TZ)
	}
	if !slices.Equal(p.def.Rules["channel"].Allowed, []string{"web", "store"}) {
		t.Errorf("allowed not cleaned: %v", p.def.Rules["channel"].Allowed)
	}
	// Fields follow the declared order, not the order of the map.
	if !slices.Equal(p.names, []string{"amount", "order_id", "channel", "order_date"}) {
		t.Errorf("names %v", p.names)
	}
}

var dqPlaceholder = regexp.MustCompile(`\{p\d+:[A-Za-z0-9()]+\}`)

// All queries of the example: user input is only ever in parameters.
func TestDQSQLUsesParameters(t *testing.T) {
	def := dqExample()
	def.Rules["channel"] = dqRule{Allowed: []string{"web'; DROP TABLE records; --", `back\slash`}}
	def.Rules["order_id"] = dqRule{Required: true, Unique: true, Pattern: strPtr(`^x'\d+$`), MinLength: ip(3)}
	def.Range = &anonRange{From: strPtr("2026-01-01T00:00:00Z"), To: strPtr("2026-02-01T00:00:00Z")}
	p, err := buildDQ(def, dqReleased, anonNow)
	if err != nil {
		t.Fatal(err)
	}
	list, count := p.recordsSQL(recordsFilter{status: "invalid", field: "amount", limit: 10, off: 5})
	queries := map[string]string{"span": p.spanSQL(), "series": p.seriesSQL("day"), "list": list, "count": count}
	secrets := []string{"DROP TABLE", "sales-data-api", "back", `\d+`, "ORD-", "order_id", "amount", "order_date", "2026-01-01",
		"2020-01-01", "100000"}
	for name, sql := range queries {
		for _, secret := range secrets {
			if strings.Contains(sql, secret) {
				t.Errorf("%s: SQL holds %q", name, secret)
			}
		}
		params := p.params(sql)
		for _, m := range dqPlaceholder.FindAllString(sql, -1) {
			key := "param_" + strings.TrimSuffix(strings.TrimPrefix(m, "{"), "}")
			key = key[:strings.Index(key, ":")]
			if _, ok := params[key]; !ok {
				t.Errorf("%s: no value for %s", name, m)
			}
		}
		if params["max_execution_time"] != "60" {
			t.Errorf("%s: max_execution_time %q", name, params["max_execution_time"])
		}
	}
	// Values are escaped for ClickHouse's escaped text and arrays.
	seen := map[string]bool{}
	for _, v := range p.qb.values {
		seen[v] = true
	}
	if !seen[`^x'\\d+$`] {
		t.Error("pattern backslashes not doubled")
	}
	if !seen[`['web\'; DROP TABLE records; --','back\\slash']`] {
		t.Errorf("allowed list not quoted: %v", p.qb.values)
	}
	if !strings.Contains(queries["list"], "LIMIT 10 OFFSET 5") || !strings.Contains(queries["list"], "c0 = 1") {
		t.Errorf("list filter: %s", queries["list"])
	}
}

func TestDQExampleChecksPerField(t *testing.T) {
	p, err := buildDQ(dqExample(), dqReleased, anonNow)
	if err != nil {
		t.Fatal(err)
	}
	bitsOf := func(i int) []string {
		var names []string
		for _, b := range p.fields[i].bits {
			names = append(names, dqCheckNames[b])
		}
		return names
	}
	want := [][]string{
		{"type", "min", "max"},
		{"minLength", "maxLength", "pattern", "duplicate"},
		{"allowed"},
		{"type", "future", "tooOld"},
	}
	for i, w := range want {
		if !slices.Equal(bitsOf(i), w) {
			t.Errorf("%s: checks %v, want %v", p.names[i], bitsOf(i), w)
		}
	}

	amount, orderID, channel := p.fields[0], p.fields[1], p.fields[2]
	// required only turns a missing value into missing; a field with no required rule counts it as ok.
	if !strings.Contains(amount.code, "m0, 2,") || !strings.Contains(channel.code, "m2, 0,") {
		t.Errorf("missing codes: %q / %q", amount.code, channel.code)
	}
	// A tag-only value is skipped before any rule.
	if !strings.Contains(amount.code, "g0, 3,") || !strings.Contains(amount.tag, "<[A-Z][A-Z0-9_]*_[0-9]+>") {
		t.Errorf("tag code: %q", amount.code)
	}
	// Rules apply only to a value that is present and not a tag.
	if !strings.HasPrefix(amount.mask, "if(NOT m0 AND NOT g0,") {
		t.Errorf("mask: %q", amount.mask)
	}
	// The type is checked first for min and max, and nothing else runs on the wrong type.
	if !strings.Contains(amount.mask, "JSONType(raw, {p") || !strings.Contains(amount.mask, "'Int64', 'UInt64', 'Double'") {
		t.Errorf("number type: %q", amount.mask)
	}
	// The duplicate check counts every occurrence: a value is looked up in the values seen more than once.
	if !strings.Contains(orderID.mask, "IN (SELECT") || !strings.Contains(orderID.mask, "HAVING count() > 1") {
		t.Errorf("duplicate: %q", orderID.mask)
	}
	// A value is "future" past received_at plus five minutes.
	if !strings.Contains(p.fields[3].mask, "addMinutes(received_at, 5)") {
		t.Errorf("future: %q", p.fields[3].mask)
	}
}

// The type is checked only when asked for, or when min, max, notFuture or notBefore need it.
func TestDQTypeIsImplied(t *testing.T) {
	cases := []struct {
		field string
		rule  dqRule
		typed bool
	}{
		{"amount", dqRule{Required: true}, false},
		{"amount", dqRule{Type: true}, true},
		{"amount", dqRule{Min: fp(0)}, true},
		{"amount", dqRule{Max: fp(0)}, true},
		{"order_date", dqRule{NotFuture: true}, true},
		{"order_date", dqRule{NotBefore: strPtr("2020-01-01T00:00:00Z")}, true},
		{"order_id", dqRule{MinLength: ip(1)}, false},
		{"qty", dqRule{Unique: true}, false},
	}
	for _, c := range cases {
		p, err := buildDQ(dqWith(c.field, c.rule), dqReleased, anonNow)
		if err != nil {
			t.Fatal(err)
		}
		if got := slices.Contains(p.fields[0].bits, bitType); got != c.typed {
			t.Errorf("%s %+v: type checked %v, want %v", c.field, c.rule, got, c.typed)
		}
	}
}

func TestDQTypeSQLPerSchemaType(t *testing.T) {
	want := map[string]string{
		"string":   "= 'String'",
		"boolean":  "= 'Bool'",
		"integer":  "IN ('Int64', 'UInt64')", // no fraction: a Double is not an integer
		"number":   "'Double'",
		"decimal":  "'Double'",
		"datetime": "parseDateTime64BestEffortOrNull",
	}
	for typ, fragment := range want {
		if sql := dqTypeSQL(typ, "{p0:String}"); !strings.Contains(sql, fragment) {
			t.Errorf("%s: %q", typ, sql)
		}
	}
	if strings.Contains(dqTypeSQL("integer", "{p0:String}"), "Double") {
		t.Error("integer accepts a number with a fraction")
	}
}

func TestDQChecksOfMask(t *testing.T) {
	if got := dqChecksOf(0); got == nil || len(got) != 0 {
		t.Errorf("empty mask: %#v", got)
	}
	mask := 1<<bitMin | 1<<bitPattern | 1<<bitTooOld
	if got := dqChecksOf(mask); !slices.Equal(got, []string{"min", "pattern", "tooOld"}) {
		t.Errorf("got %v", got)
	}
	all := 0
	for i := range dqCheckNames {
		all |= 1 << i
	}
	if len(dqChecksOf(all)) != 10 {
		t.Error("not every check has a bit")
	}
}

func TestDQSeriesColumns(t *testing.T) {
	p, err := buildDQ(dqExample(), dqReleased, anonNow)
	if err != nil {
		t.Fatal(err)
	}
	sql := p.seriesSQL("day")
	for _, col := range []string{"AS b", "AS t", "AS r0", "AS r2", "AS f0_0", "AS f3_3", "AS x0_1", "AS x1_7", "AS x3_9", "AS x2_6"} {
		if !strings.Contains(sql, col) {
			t.Errorf("no column %s", col)
		}
	}
	if strings.Contains(sql, "AS x0_6") {
		t.Error("a check the field does not have")
	}
	// Every number is sent as text, so ClickHouse 64-bit quoting does not matter.
	if !strings.Contains(sql, "toString(count()) AS t") {
		t.Error("count is not text")
	}
}

func TestDQRecordsBodyValidation(t *testing.T) {
	def := dqExample()
	n := func(v int) *int { return &v }
	cases := []struct {
		name string
		body dqRecordsBody
		ok   bool
	}{
		{"valid", dqRecordsBody{Definition: def, Status: "invalid"}, true},
		{"missing", dqRecordsBody{Definition: def, Status: "missing", Field: "amount", Limit: n(100), Offset: n(10000)}, true},
		{"bad status", dqRecordsBody{Definition: def, Status: "failed"}, false},
		{"skipped is not a filter", dqRecordsBody{Definition: def, Status: "skipped"}, false},
		{"no status", dqRecordsBody{Definition: def}, false},
		{"field not in definition", dqRecordsBody{Definition: def, Status: "ok", Field: "qty"}, false},
		{"limit 0", dqRecordsBody{Definition: def, Status: "ok", Limit: n(0)}, false},
		{"limit 101", dqRecordsBody{Definition: def, Status: "ok", Limit: n(101)}, false},
		{"offset -1", dqRecordsBody{Definition: def, Status: "ok", Offset: n(-1)}, false},
		{"from not a time", dqRecordsBody{Definition: def, Status: "ok", From: strPtr("x")}, false},
		{"from after to", dqRecordsBody{Definition: def, Status: "ok", From: strPtr("2026-02-01T00:00:00Z"), To: strPtr("2026-01-01T00:00:00Z")}, false},
	}
	for _, c := range cases {
		f, err := checkDQRecordsBody(c.body)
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

func TestReadDQRecords(t *testing.T) {
	out := []byte(`{"id":"i1","ms":"1780000000000","rst":"1","raw":"{\"amount\":-5}","fc0":"1","fk0":"2","fc1":"0","fk1":"0"}` + "\n")
	recs, err := readDQRecords(out, []string{"amount", "order_id"})
	if err != nil || len(recs) != 1 {
		t.Fatal(err, recs)
	}
	r := recs[0]
	if r.Status != "invalid" || r.Fields["amount"].Status != "invalid" || !slices.Equal(r.Fields["amount"].Checks, []string{"min"}) ||
		r.Fields["order_id"].Status != "ok" || r.Fields["order_id"].Checks == nil || string(r.Data) != `{"amount":-5}` {
		t.Errorf("got %+v", r)
	}
	if _, err := readDQRecords([]byte(`{"id":"i","ms":"1","rst":"9","raw":"{}"}`), nil); err == nil {
		t.Error("bad status code accepted")
	}
}

func TestDQRunRequestDefinition(t *testing.T) {
	base := dqExample()
	base.Range = &anonRange{Last: &lastDef{N: 7, Unit: "day"}}
	base.Bucket, base.TZ = "day", "Europe/Helsinki"
	api, bucket := "other", "week"

	def, err := dqRunRequest{API: &api, Bucket: &bucket, TZ: "UTC", Rules: map[string]dqRule{"qty": {Required: true}}}.definition(&base)
	if err != nil || def.API != "other" || def.Bucket != "week" || def.TZ != "Europe/Helsinki" || def.Range.Last == nil || len(def.Rules) != 4 {
		t.Errorf("template overrides: %+v %v", def, err)
	}
	def, err = dqRunRequest{Range: []byte(`null`)}.definition(&base)
	if err != nil || def.Range != nil {
		t.Errorf("null range with a template is all time: %+v %v", def.Range, err)
	}
	def, err = dqRunRequest{Range: []byte(`{"from":"2026-01-01T00:00:00Z"}`)}.definition(&base)
	if err != nil || def.Range == nil || def.Range.From == nil {
		t.Errorf("range override: %+v %v", def.Range, err)
	}
	if _, err = (dqRunRequest{Range: []byte(`"x"`)}).definition(nil); statusOf(err) != http.StatusBadRequest {
		t.Errorf("bad range: %v", err)
	}
	def, _ = dqRunRequest{API: &api, Rules: base.Rules, TZ: "UTC"}.definition(nil)
	if def.API != "other" || def.TZ != "UTC" || len(def.Rules) != 4 {
		t.Errorf("plain: %+v", def)
	}
}

func TestDQSaveRunGuards(t *testing.T) {
	to := "2026-12-01T00:00:00Z"
	run := func(_ context.Context, def dqDef) (dqResult, error) {
		return dqResult{Definition: def, Total: 3, Records: dqCounts{OK: 3}}, nil
	}
	good := dqSavedRunBody{Name: "check", Definition: dqExample()}
	good.Definition.Range = &anonRange{To: &to}

	noRange, last, noTo, noName := good, good, good, good
	noRange.Definition.Range = nil
	last.Definition.Range = &anonRange{Last: &lastDef{N: 1, Unit: "day"}}
	noTo.Definition.Range = &anonRange{From: &to}
	noName.Name = " "
	for name, in := range map[string]dqSavedRunBody{"no range": noRange, "last": last, "no to": noTo, "no name": noName} {
		store := &fakeRuns{}
		if _, err := saveDQRun(context.Background(), store, run, in); statusOf(err) != http.StatusBadRequest {
			t.Errorf("%s: got %v, want 400", name, err)
		}
		if len(store.rows) != 0 {
			t.Errorf("%s: stored", name)
		}
	}
	store := &fakeRuns{count: dqMaxRuns - 1}
	if id, err := saveDQRun(context.Background(), store, run, good); err != nil || id != dqMaxRuns {
		t.Fatalf("500th: id %d err %v", id, err)
	}
	if !strings.Contains(string(store.rows[0].Result), `"records"`) || strings.Contains(string(store.rows[0].Result), `"data":`) {
		t.Errorf("result: %s", store.rows[0].Result)
	}
	if _, err := saveDQRun(context.Background(), store, run, good); statusOf(err) != http.StatusConflict {
		t.Errorf("501st: got %v, want 409", err)
	}
}

func TestDQResultShape(t *testing.T) {
	// The time of a bucket is read like the anonymization check's.
	p, err := buildDQ(dqExample(), dqReleased, anonNow)
	if err != nil {
		t.Fatal(err)
	}
	line := map[string]string{"b": "1780000000", "t": "5", "r0": "3", "r1": "1", "r2": "1"}
	for i := range p.names {
		for code := range dqCodeNames {
			line["f"+string(rune('0'+i))+"_"+string(rune('0'+code))] = "1"
		}
	}
	b, err := readDQBucket(line, p, "day")
	if err != nil || b.Total != 5 || b.Records != (dqCounts{OK: 3, Invalid: 1, Missing: 1}) ||
		b.Fields["amount"] != (dqFieldCounts{OK: 1, Invalid: 1, Missing: 1, Skipped: 1}) || b.To <= b.From {
		t.Errorf("got %+v %v", b, err)
	}
	_ = time.Now
}
