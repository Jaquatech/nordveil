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
