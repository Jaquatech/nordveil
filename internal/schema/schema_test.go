package schema

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestValidateRequiredFieldsOnly(t *testing.T) {
	fields := []Field{
		{Name: "id", Type: "string", Required: true},
		{Name: "count", Type: "integer", Required: true},
		{Name: "at", Type: "datetime", Required: true},
		{Name: "note", Type: "number"},
	}
	isTag := func(s string) bool { return s == "<ID_1>" }
	cases := []struct {
		record string
		want   int
	}{
		{`{"id":"a","count":2,"at":"2026-12-05T10:00:00Z","note":"not a number","extra":1}`, 0},
		{`{"id":"<ID_1>","count":"<ID_1>","at":"2026-12-05T10:00:00+02:00"}`, 0},
		{`{"id":null,"count":1.5,"at":"yesterday"}`, 3},
		{`{}`, 3},
	}
	for _, c := range cases {
		decoder := json.NewDecoder(strings.NewReader(c.record))
		decoder.UseNumber()
		var record map[string]any
		if err := decoder.Decode(&record); err != nil {
			t.Fatal(err)
		}
		if got := Validate(fields, record, isTag); len(got) != c.want {
			t.Errorf("%s: got %v, want %d problems", c.record, got, c.want)
		}
	}
}

func TestCheck(t *testing.T) {
	if err := Check([]Field{{Name: "a", Type: "string"}}); err != nil {
		t.Fatal(err)
	}
	for _, bad := range [][]Field{nil, {{Name: "a b", Type: "string"}}, {{Name: "a", Type: "text"}},
		{{Name: "a", Type: "string"}, {Name: "a", Type: "string"}}} {
		if Check(bad) == nil {
			t.Errorf("%v: expected an error", bad)
		}
	}
}

func intPtr(n int) *int { return &n }

func TestCheckDecimals(t *testing.T) {
	fields := []Field{{Name: "amount", Type: "decimal"}}
	if err := Check(fields); err != nil {
		t.Fatal(err)
	}
	if fields[0].Decimals == nil || *fields[0].Decimals != 2 {
		t.Fatalf("decimals without a value stored as %v, want 2", fields[0].Decimals)
	}
	for _, ok := range []int{0, 6} {
		if err := Check([]Field{{Name: "amount", Type: "decimal", Decimals: intPtr(ok)}}); err != nil {
			t.Errorf("decimals %d: %v", ok, err)
		}
	}
	for _, bad := range []Field{
		{Name: "amount", Type: "decimal", Decimals: intPtr(7)},
		{Name: "amount", Type: "decimal", Decimals: intPtr(-1)},
		{Name: "label", Type: "string", Decimals: intPtr(2)},
	} {
		if Check([]Field{bad}) == nil {
			t.Errorf("%s %s decimals %v: expected an error", bad.Name, bad.Type, *bad.Decimals)
		}
	}
}

func TestValidateDecimal(t *testing.T) {
	fields := []Field{{Name: "amount", Type: "decimal", Required: true, Decimals: intPtr(2)}}
	isTag := func(s string) bool { return s == "<AMOUNT_1>" }
	cases := []struct {
		record string
		want   int
	}{
		{`{"amount":12.3456}`, 0},
		{`{"amount":5}`, 0},
		{`{"amount":"<AMOUNT_1>"}`, 0},
		{`{"amount":"12"}`, 1},
		{`{}`, 1},
	}
	for _, c := range cases {
		decoder := json.NewDecoder(strings.NewReader(c.record))
		decoder.UseNumber()
		var record map[string]any
		if err := decoder.Decode(&record); err != nil {
			t.Fatal(err)
		}
		if got := Validate(fields, record, isTag); len(got) != c.want {
			t.Errorf("%s: got %v, want %d problems", c.record, got, c.want)
		}
	}
}
