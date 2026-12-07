package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/Jaquatech/nordveil/internal/schema"
)

var suggestFields = []schema.Field{
	{Name: "id", Type: "string", Required: true},
	{Name: "customer_id", Type: "integer", Required: true},
	{Name: "note_id", Type: "string"},
	{Name: "ref_id", Type: "string", Required: true},
	{Name: "extra_id", Type: "string", Required: true},
	{Name: "amount", Type: "decimal", Required: true},
	{Name: "delta", Type: "number"},
	{Name: "created", Type: "datetime", Required: true},
	{Name: "channel", Type: "string", Reportable: true},
	{Name: "secret", Type: "string"}, // not reportable
	{Name: "paid", Type: "boolean"},
	{Name: "few", Type: "string", Reportable: true},
}

func TestSuggestRules(t *testing.T) {
	values := map[string]dqValues{
		"channel": {Records: 20, Distinct: []string{"web", "store", "app"}},
		"secret":  {Records: 500, Distinct: []string{"a", "b"}}, // never suggested: not reportable
		"few":     {Records: 19, Distinct: []string{"x"}},
	}
	rules := suggestRules(suggestFields, map[string]bool{"delta": true}, values)

	if r := rules["id"]; !r.Required || !r.Type || !r.Unique {
		t.Errorf("id: %+v", r)
	}
	if !rules["customer_id"].Unique || !rules["customer_id"].Required || rules["customer_id"].Min == nil {
		t.Errorf("customer_id: %+v", rules["customer_id"])
	}
	if rules["note_id"].Unique { // not required
		t.Error("note_id is not required")
	}
	if !rules["ref_id"].Unique || rules["extra_id"].Unique { // at most 3 unique fields
		t.Errorf("unique cap: ref_id %v extra_id %v", rules["ref_id"].Unique, rules["extra_id"].Unique)
	}
	if r := rules["amount"]; r.Min == nil || *r.Min != 0 || !r.Required {
		t.Errorf("amount: %+v", r)
	}
	if rules["delta"].Min != nil {
		t.Error("delta has a negative value: no min")
	}
	if r := rules["created"]; !r.NotFuture || !r.Type {
		t.Errorf("created: %+v", r)
	}
	if !slices.Equal(rules["channel"].Allowed, []string{"app", "store", "web"}) {
		t.Errorf("channel allowed %v (sorted)", rules["channel"].Allowed)
	}
	if rules["secret"].Allowed != nil {
		t.Error("values of a field that is not reportable")
	}
	if rules["few"].Allowed != nil {
		t.Error("19 records are too few")
	}
	if r := rules["paid"]; r.Required || !r.Type || r.Min != nil || r.Allowed != nil {
		t.Errorf("paid: %+v", r)
	}
	// What is suggested is a valid definition.
	if _, err := buildDQ(dqDef{API: "x", Rules: rules}, suggestFields, anonNow); err != nil {
		t.Errorf("suggestion is not valid: %v", err)
	}
}

func TestSuggestAllowedBounds(t *testing.T) {
	f := []schema.Field{{Name: "c", Type: "string", Reportable: true}}
	ten := make([]string, 10)
	for i := range ten {
		ten[i] = string(rune('a' + i))
	}
	cases := []struct {
		name string
		v    dqValues
		want bool
	}{
		{"one value", dqValues{Records: 20, Distinct: []string{"a"}}, true},
		{"ten values", dqValues{Records: 100, Distinct: ten}, true},
		{"eleven values", dqValues{Records: 100, Distinct: append(slices.Clone(ten), "k")}, false},
		{"no value", dqValues{Records: 100}, false},
		{"19 records", dqValues{Records: 19, Distinct: []string{"a"}}, false},
	}
	for _, c := range cases {
		got := suggestRules(f, nil, map[string]dqValues{"c": c.v})["c"].Allowed != nil
		if got != c.want {
			t.Errorf("%s: allowed suggested = %v", c.name, got)
		}
	}
}

func TestSuggestOmitsEmptyRules(t *testing.T) {
	rules := suggestRules(suggestFields, nil, nil)
	for name, r := range rules {
		if !r.set() {
			t.Errorf("%s: empty rule kept", name)
		}
	}
	if rules["paid"].Required || rules["paid"].Allowed != nil {
		t.Error("false and empty rules are omitted")
	}
}

func TestSuggestCapsAtMaxRules(t *testing.T) {
	var fs []schema.Field
	for i := range 40 {
		fs = append(fs, schema.Field{Name: "f" + string(rune('a'+i/26)) + string(rune('a'+i%26)), Type: "boolean"})
	}
	if n := len(suggestRules(fs, nil, nil)); n != dqMaxRules {
		t.Errorf("got %d rules, want %d", n, dqMaxRules)
	}
}

func TestSuggestSQL(t *testing.T) {
	q, neg, vals, numeric, strs := suggestSQL("sales", suggestFields, anonNow)
	if !slices.Equal(numeric, []string{"customer_id", "amount", "delta"}) || !slices.Equal(strs, []string{"channel", "few"}) {
		t.Fatalf("numeric %v strings %v", numeric, strs)
	}
	for _, sql := range []string{neg, vals} {
		for _, name := range []string{"sales", "secret", "channel", "amount", "delta"} {
			if strings.Contains(sql, name) {
				t.Errorf("SQL holds %q: %s", name, sql)
			}
		}
		if p := paramsFor(sql, q.values); len(p) < 2 {
			t.Errorf("no parameters: %s", sql)
		}
	}
	// Values are read only for the reportable string fields: two of the twelve.
	if strings.Count(vals, "groupUniqArrayIf(11)") != 2 {
		t.Errorf("values: %s", vals)
	}
	if !strings.Contains(vals, "received_at >=") || strings.Contains(neg, "received_at") {
		t.Error("values cover 30 days, negatives all records")
	}
	// A schema with no numeric field or no reportable string field needs no such query.
	_, neg, vals, _, _ = suggestSQL("s", []schema.Field{{Name: "a", Type: "boolean"}}, anonNow)
	if neg != "" || vals != "" {
		t.Error("queries for nothing")
	}
}
