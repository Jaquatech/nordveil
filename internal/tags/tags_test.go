package tags

import (
	"reflect"
	"testing"
)

func TestFields(t *testing.T) {
	got := Fields(map[string]any{
		"email": "<EMAIL_1>",
		"note":  "call <PHONE_12> today",
		"user":  map[string]any{"name": "<NAME_2>", "city": "Oulu"},
		"list":  []any{"x", "<IBAN_1>"},
		"html":  "<b>bold</b>",
		"plain": "EMAIL_1",
	})
	want := []string{"email", "list", "note", "user.name"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestOnly(t *testing.T) {
	cases := []struct {
		in   string
		want bool
	}{
		{"<EMAIL_1>", true},
		{"  <EMAIL_1> <PHONE_2>\n", true},
		{"call <PHONE_1>", false},
		{"plain@example.com", false},
		{"", false},
	}
	for _, c := range cases {
		if got := Only(c.in); got != c.want {
			t.Errorf("Only(%q) = %v, want %v", c.in, got, c.want)
		}
	}
}

func TestExtract(t *testing.T) {
	cases := []struct {
		in   string
		want []string
	}{
		{"<EMAIL_1>", []string{"<EMAIL_1>"}},
		{"VPN fails from <IPV4_1>, call <PHONE_1> or <IPV4_1> (liisa@example.com)", []string{"<IPV4_1>", "<PHONE_1>"}},
		{"plain@example.com", nil},
		{"", nil},
	}
	for _, c := range cases {
		if got := Extract(c.in); !reflect.DeepEqual(got, c.want) {
			t.Errorf("Extract(%q) = %v, want %v", c.in, got, c.want)
		}
	}
}
