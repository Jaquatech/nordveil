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
