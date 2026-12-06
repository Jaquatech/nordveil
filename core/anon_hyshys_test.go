package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Jaquatech/nordveil/internal/hyshys"
	"github.com/Jaquatech/nordveil/internal/schema"
)

func TestAnonExpectValidation(t *testing.T) {
	eleven := []string{"EMAIL", "HETU", "NAME", "PHONE", "IPV4", "IBAN", "CARD", "JWT", "API_KEY", "AWS_KEY", "SECRET"}
	cases := []struct {
		name     string
		expect   map[string][]string
		ok       bool
		contains string
	}{
		{"none", nil, true, ""},
		{"one label", map[string][]string{"email": {"EMAIL"}}, true, ""},
		{"two labels", map[string][]string{"email": {"EMAIL", "NAME"}}, true, ""},
		{"empty list is any", map[string][]string{"email": {}}, true, ""},
		{"field not chosen", map[string][]string{"name": {"NAME"}}, false, `"name"`},
		{"unknown field", map[string][]string{"nope": {"NAME"}}, false, `"nope"`},
		{"unknown label", map[string][]string{"email": {"FOO_BAR"}}, false, `"FOO_BAR"`},
		{"lower case label", map[string][]string{"email": {"email"}}, false, `"email"`},
		{"ten labels", map[string][]string{"email": eleven[:10]}, true, ""},
		{"eleven labels", map[string][]string{"email": eleven}, false, `"email"`},
	}
	for _, c := range cases {
		def := anonDefOf("email")
		def.Expect = c.expect
		p, err := buildAnon(def, anonFields, anonNow)
		if c.ok != (err == nil) {
			t.Errorf("%s: err = %v", c.name, err)
			continue
		}
		if err != nil && (statusOf(err) != http.StatusBadRequest || !strings.Contains(err.Error(), c.contains)) {
			t.Errorf("%s: got %d %q, want 400 naming %s", c.name, statusOf(err), err, c.contains)
		}
		if err == nil && c.name == "empty list is any" && p.def.Expect != nil {
			t.Errorf("an empty list is kept: %v", p.def.Expect)
		}
	}
	// A repeated label counts once.
	def := anonDefOf("email")
	def.Expect = map[string][]string{"email": {"EMAIL", "EMAIL"}}
	p, err := buildAnon(def, anonFields, anonNow)
	if err != nil || len(p.def.Expect["email"]) != 1 {
		t.Errorf("duplicate label: %v %v", p, err)
	}
}

func TestAnonClassificationFragments(t *testing.T) {
	plain := anonCodeSQL("{p0:String}", "")
	if strings.Contains(plain, "arrayAll") || strings.Contains(plain, "Array(String)") || strings.Contains(plain, "@") {
		t.Errorf("fragment without an expected list: %s", plain)
	}
	if !strings.Contains(plain, `'^\\s*(<[A-Z][A-Z0-9_]*_[0-9]+>\\s*)+$'), 1,`) {
		t.Errorf("only-tags branch is not ok: %s", plain)
	}
	if anonWrongSQL("{p0:String}", "") != "0" {
		t.Error("no expected list, no wrong label")
	}

	exp := anonCodeSQL("{p0:String}", "{expect0:Array(String)}")
	want := `if(arrayAll(l -> has({expect0:Array(String)}, l), extractAll(JSONExtractString(raw, {p0:String}), '<([A-Z][A-Z0-9_]*)_[0-9]+>')), 1, 2)`
	if !strings.Contains(exp, want) || strings.Contains(exp, "@") {
		t.Errorf("fragment with an expected list: %s", exp)
	}
	wrong := anonWrongSQL("{p0:String}", "{expect0:Array(String)}")
	if !strings.Contains(wrong, "AND NOT arrayAll(l -> has({expect0:Array(String)}, l)") || !strings.HasPrefix(wrong, "toUInt8(") {
		t.Errorf("wrong label fragment: %s", wrong)
	}
}

func TestAnonExpectAndLabelsStayParameters(t *testing.T) {
	released := []schema.Field{{Name: "email", Type: "string"}, {Name: "note", Type: "string"}}
	def := anonDefOf("email", "note")
	def.Expect = map[string][]string{"email": {"EMAIL", "TAX_ID_PERSON"}}
	p, err := buildAnon(def, released, anonNow)
	if err != nil {
		t.Fatal(err)
	}
	series := p.seriesSQL("day")
	tagsSQL := p.tagsSQL()
	for name, sql := range map[string]string{"series": series, "tags": tagsSQL} {
		for _, bad := range []string{"EMAIL", "TAX_ID_PERSON", "email", "note"} {
			if strings.Contains(sql, bad) {
				t.Errorf("%s SQL holds %q: %s", name, bad, sql)
			}
		}
	}
	if got := p.qb.values["param_expect0"]; got != "['EMAIL','TAX_ID_PERSON']" {
		t.Errorf("expect0 = %q", got)
	}
	if _, ok := p.qb.values["param_expect1"]; ok {
		t.Error("a field without an expected list got a parameter")
	}
	if !strings.Contains(series, "countIf(w0 = 1)) AS w0") || !strings.Contains(series, "countIf(w1 = 1)) AS w1") {
		t.Errorf("series lacks the wrong label counts: %s", series)
	}
	params := p.params(series)
	if params["param_expect0"] == "" || params["max_execution_time"] != "60" {
		t.Errorf("series params: %v", params)
	}

	// The tags query: detector labels and patterns are parameters too; one query, text columns only.
	for _, label := range hyshys.DetectorLabels() {
		if strings.Contains(tagsSQL, "'"+label+"'") {
			t.Errorf("label %s inlined", label)
		}
	}
	for label, pattern := range hyshys.SQLPatterns() {
		found, foundLabel := false, false
		for _, v := range p.qb.values {
			found = found || v == escapeParam(pattern)
			foundLabel = foundLabel || v == label
		}
		if !found || !foundLabel {
			t.Errorf("%s: pattern or label is not a parameter", label)
		}
	}
	for _, c := range topColumns(t, tagsSQL) {
		if !strings.HasPrefix(c, "toString(") {
			t.Errorf("tags column not text: %s", c)
		}
	}
	if !strings.Contains(tagsSQL, "LIMIT 30 BY t.1, t.2") || p.params(tagsSQL)["max_execution_time"] != "60" {
		t.Errorf("tags query: %s", tagsSQL)
	}
	if strings.Count(tagsSQL, "FROM records") != 1 {
		t.Errorf("tags query should scan the records once: %s", tagsSQL)
	}
}

func TestReadTagRows(t *testing.T) {
	fresh := func() []anonField {
		return []anonField{{Name: "a", Labels: []tagCount{}, Leaks: []leakCount{}}, {Name: "b", Labels: []tagCount{}, Leaks: []leakCount{}}}
	}
	fields := fresh()
	rows := []map[string]string{
		{"fi": "0", "kd": "1", "lb": "EMAIL", "n": "5"},
		{"fi": "0", "kd": "1", "lb": "FOO_BAR", "n": "2"},
		{"fi": "1", "kd": "2", "lb": "HETU", "n": "1"},
	}
	if err := readTagRows(rows, fields); err != nil {
		t.Fatal(err)
	}
	if len(fields[0].Labels) != 2 || !fields[0].Labels[0].Known || fields[0].Labels[1].Known || fields[0].Labels[1].Label != "FOO_BAR" {
		t.Errorf("labels: %+v", fields[0].Labels)
	}
	if len(fields[1].Leaks) != 1 || fields[1].Leaks[0] != (leakCount{Label: "HETU", Messages: 1}) {
		t.Errorf("leaks: %+v", fields[1].Leaks)
	}
	if err := readTagRows([]map[string]string{{"fi": "9", "kd": "1", "lb": "X", "n": "1"}}, fresh()); err == nil {
		t.Error("a bad field position was accepted")
	}
}

func TestDescribeField(t *testing.T) {
	f := describeField("failed", "131052-308T")
	if len(f.Labels) != 0 || f.Labels == nil || len(f.Detected) == 0 || f.Detected[0] != (hyshys.Hit{Label: "HETU", Checked: true}) {
		t.Errorf("failed hetu: %+v", f)
	}
	// Tags are not data: a tag next to text gives labels, and detection sees only the text.
	f = describeField("partial", "<PHONE_1> write to a@example.fi")
	if len(f.Labels) != 1 || f.Labels[0] != "PHONE" || len(f.Detected) != 1 || f.Detected[0].Label != "EMAIL" {
		t.Errorf("partial: %+v", f)
	}
	f = describeField("ok", "<EMAIL_1>")
	if len(f.Detected) != 0 || f.Detected == nil {
		t.Errorf("ok value: %+v", f)
	}
	f = describeField("missing", "")
	if f.Labels == nil || f.Detected == nil {
		t.Error("lists must be empty, not null")
	}
}

func TestLabelsRoute(t *testing.T) {
	rec := httptest.NewRecorder()
	labelsRoute(rec, httptest.NewRequest("GET", "/api/anon/labels", nil))
	if rec.Code != 200 || rec.Header().Get("Cache-Control") != "max-age=3600" {
		t.Fatalf("%d %v", rec.Code, rec.Header())
	}
	var out struct {
		Source string `json:"source"`
		Labels []struct {
			Label string `json:"label"`
		} `json:"labels"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || out.Source == "" || len(out.Labels) != 29 {
		t.Errorf("body: %v %q %d", err, out.Source, len(out.Labels))
	}
}
