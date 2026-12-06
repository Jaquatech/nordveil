package hyshys

import (
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"
)

func TestCatalogueHasEveryLabel(t *testing.T) {
	want := []string{"EMAIL", "HETU", "NAME", "PHONE", "TAX_ID_PERSON", "SOCIAL_SECURITY", "DOCUMENT", "NATIONAL_ID",
		"POSTAL", "IPV4", "PRIVATE_KEY", "JWT", "API_KEY", "AWS_KEY", "SECRET", "IBAN", "CARD", "BANK",
		"SEPA_CREDITOR_ID", "RF_REFERENCE", "BIC", "BUSINESS_ID", "ORG", "VAT", "COMPANY_ID", "LEITWEG_ID",
		"TAX_ID_COMPANY", "EORI", "LEI"}
	for _, label := range want {
		e, ok := Lookup(label)
		if !ok {
			t.Errorf("label %s missing", label)
			continue
		}
		if e.Summary == "" || e.UsedFor == "" || e.Group == "" || len(e.Rules) == 0 {
			t.Errorf("label %s has an empty text or no rules: %+v", label, e)
		}
		for _, r := range e.Rules {
			if r.Name == "" || r.Check == "" || r.Pattern == "" || r.Stage == "" {
				t.Errorf("label %s rule %q is incomplete", label, r.Name)
			}
		}
	}
	if _, ok := Lookup("FOO_BAR"); ok {
		t.Error("an unknown label was found")
	}
	if Source() != "HysHys 0.6.0 rule catalogue, generated 2026-12-06" {
		t.Errorf("source = %q", Source())
	}
}

func TestCatalogueDetails(t *testing.T) {
	email, _ := Lookup("EMAIL")
	if !email.DefaultOn || len(email.Countries) != 0 || email.Group != "People and contact" {
		t.Errorf("email = %+v", email)
	}
	hetu, _ := Lookup("HETU")
	if !hetu.DefaultOn || !reflect.DeepEqual(hetu.Countries, []string{"FI"}) || len(hetu.Rules) != 2 {
		t.Errorf("hetu = %+v", hetu)
	}
	name, _ := Lookup("NAME")
	if name.DefaultOn {
		t.Error("NAME is off by default")
	}
	secret, _ := Lookup("SECRET")
	if len(secret.Rules) != 3 || secret.Rules[0].Stage != "Pre" {
		t.Errorf("secret rules = %+v", secret.Rules)
	}
	vat, _ := Lookup("VAT")
	if vat.DefaultOn || len(vat.Rules) < 30 {
		t.Errorf("vat = %d rules, default %v", len(vat.Rules), vat.DefaultOn)
	}
}

func TestCatalogueSorted(t *testing.T) {
	c := Catalogue()
	if len(c) != 29 {
		t.Errorf("%d labels", len(c))
	}
	if !sort.SliceIsSorted(c, func(i, j int) bool {
		if c[i].Group != c[j].Group {
			return c[i].Group < c[j].Group
		}
		return c[i].Label < c[j].Label
	}) {
		t.Error("catalogue is not sorted by group and label")
	}
}

// has reports a hit of the label; checked says whether it must be a checked hit.
func has(text, label string, checked bool) bool {
	for _, h := range Detect(text) {
		if h.Label == label {
			return h.Checked == checked
		}
	}
	return false
}

func TestDetect(t *testing.T) {
	cases := []struct {
		name, text, label string
		valid             bool // true: a checked hit; false: no checked hit
	}{
		{"hetu valid", "id 131052-308T here", "HETU", true},
		{"hetu bad check", "131052-308X", "HETU", false},
		{"hetu bad date", "311352-308T", "HETU", false},
		{"email", "write to anna.virtanen@example.fi today", "EMAIL", true},
		{"no email", "anna at example.fi", "EMAIL", false},
		{"iban valid", "pay FI21 1234 5600 0007 85 now", "IBAN", true},
		{"iban compact", "FI2112345600000785", "IBAN", true},
		{"iban changed digit", "FI21 1234 5600 0007 86", "IBAN", false},
		{"card valid", "4111 1111 1111 1111", "CARD", true},
		{"card dashes", "4111-1111-1111-1111", "CARD", true},
		{"card invalid", "4111 1111 1111 1112", "CARD", false},
		{"ipv4 valid", "from 192.168.1.10 ok", "IPV4", true},
		{"ipv4 invalid", "300.1.1.1", "IPV4", false},
		{"phone valid", "call +358 40 1234567", "PHONE", true},
		{"phone short", "12345", "PHONE", false},
		{"phone date", "on 2026-12-06 it", "PHONE", false},
		{"phone date dmy", "on 06.12.2026 it", "PHONE", false},
		{"phone in uuid", "123e4567-e89b-12d3-a456-426614174000", "PHONE", false},
		{"business id valid", "Y-tunnus 2077474-0", "BUSINESS_ID", true},
		{"business id bad check", "2077474-1", "BUSINESS_ID", false},
		{"jwt", "eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxMjM0NTY3ODkwIn0.abcdefghijkl", "JWT", true},
		{"api key", "sk-ant-abcdefghijklmnopqrstuvwx", "API_KEY", true},
		{"aws key", "AKIAABCDEFGHIJKLMNOP", "AWS_KEY", true},
		{"private key", "-----BEGIN RSA PRIVATE KEY-----\nabc\n-----END RSA PRIVATE KEY-----", "PRIVATE_KEY", true},
		{"secret key=value", `password=hunter2hunter2`, "SECRET", true},
		{"secret json", `{"db_password": "abc def"}`, "SECRET", true},
		{"no secret", "the password is long", "SECRET", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := has(c.text, c.label, true); got != c.valid {
				t.Errorf("%s: checked hit = %v, want %v (hits %v)", c.text, got, c.valid, Detect(c.text))
			}
		})
	}
}

func TestDetectPatternOnly(t *testing.T) {
	if !has("131052-308X", "HETU", false) {
		t.Error("a wrong check character is still a pattern-only hit")
	}
	if !has("4111 1111 1111 1112", "CARD", false) {
		t.Error("a wrong Luhn sum is still a pattern-only hit")
	}
	if Detect("nothing personal here") != nil {
		t.Error("expected no hits")
	}
}

func TestHitsHoldNoText(t *testing.T) {
	typ := reflect.TypeOf(Hit{})
	if typ.NumField() != 2 || typ.Field(0).Type.Kind() != reflect.String || typ.Field(1).Type.Kind() != reflect.Bool {
		t.Fatal("Hit must be a label and a flag only")
	}
	secret := "anna.virtanen@example.fi"
	for _, h := range Detect("mail " + secret + " now") {
		if strings.Contains(h.Label, "anna") || strings.Contains(h.Label, "example") {
			t.Errorf("hit holds text: %+v", h)
		}
	}
}

func TestSQLPatternsCompile(t *testing.T) {
	patterns := SQLPatterns()
	labels := DetectorLabels()
	if len(patterns) != len(labels) || len(labels) != 12 {
		t.Fatalf("%d patterns, %d labels", len(patterns), len(labels))
	}
	for _, label := range labels {
		p, ok := patterns[label]
		if !ok {
			t.Errorf("no pattern for %s", label)
			continue
		}
		if _, err := regexp.Compile(p); err != nil {
			t.Errorf("%s: %v", label, err)
		}
		if _, ok := Lookup(label); !ok {
			t.Errorf("detector label %s is not in the catalogue", label)
		}
	}
}

func TestTagLabels(t *testing.T) {
	got := TagLabels("<EMAIL_1> and <TAX_ID_PERSON_12> <EMAIL_2> <foo_1> <FOO_BAR_1>")
	want := []string{"EMAIL", "TAX_ID_PERSON", "FOO_BAR"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}
