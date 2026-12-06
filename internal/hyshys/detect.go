package hyshys

import (
	"regexp"
	"strings"
	"time"
)

// Detectors for the personal data that the default-on built-in HysHys rules find. They use the catalogue's
// patterns and checks. A hit names the label only, never the matched text.

// Hit says that text of a label was found. Checked is true when the check of the rule ran and passed (a checksum,
// a date, a structure), or when the rule has no check beyond its pattern; false when only the pattern matched.
type Hit struct {
	Label   string `json:"label"`
	Checked bool   `json:"checked"`
}

// detector is one rule: its pattern and its check of a match. A nil check accepts every match.
type detector struct {
	label   string
	pattern string
	re      *regexp.Regexp
	check   func(text string, start, end int) bool
}

const (
	patEmail      = `[A-Za-z0-9._%+\-]+@[A-Za-z0-9\-]+(?:\.[A-Za-z0-9\-]+)*\.[A-Za-z]{2,}`
	patHetu       = `\b\d{6}[-+A-FU-Y]\d{3}[0-9A-FHJ-NPR-Y]\b`
	patPhone      = `\+?\d[\d ().\-]{5,}\d`
	patIPv4       = `\b(?:(?:25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)\.){3}(?:25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)\b`
	patIBAN       = `\b[A-Z]{2}[0-9]{2}(?: ?[A-Z0-9]{4}){2,7}(?: ?[A-Z0-9]{1,3})?\b`
	patCard       = `\b\d(?:[ -]?\d){12,18}\b`
	patJWT        = `\beyJ[A-Za-z0-9_\-]{8,}\.eyJ[A-Za-z0-9_\-]{8,}\.[A-Za-z0-9_\-]{8,}`
	patAPIKey     = `\b(?:sk-(?:ant-|proj-)?[A-Za-z0-9_\-]{20,}|gh[pousr]_[A-Za-z0-9]{36,}|xox[abprs]-[A-Za-z0-9\-]{10,}|AIza[0-9A-Za-z_\-]{35})`
	patAWSKey     = `\b(?:AKIA|ASIA)[0-9A-Z]{16}\b`
	patBusinessID = `\b\d{7}-\d\b`
	patPrivateKey = `(?s)-----BEGIN [A-Z ]*PRIVATE KEY-----.+?-----END [A-Z ]*PRIVATE KEY-----`
	// The catalogue describes the value as "in quotes, or up to the next space, quote, comma or semicolon".
	patSecret = `(?i)(?:\b|_)(?:password|passwd|pwd|secret|token|api[_-]?key)\b(?:\\?["'])?[ \t]*[:=][ \t]*(?:"[^"]+"|'[^']+'|[^\s"',;]+)`
)

var detectors = []detector{
	{label: "EMAIL", pattern: patEmail},
	{label: "HETU", pattern: patHetu, check: func(s string, a, b int) bool { return validHetu(s[a:b]) }},
	{label: "PHONE", pattern: patPhone, check: validPhone},
	{label: "IPV4", pattern: patIPv4},
	{label: "IBAN", pattern: patIBAN, check: func(s string, a, b int) bool { return validIBAN(s[a:b]) }},
	{label: "CARD", pattern: patCard, check: func(s string, a, b int) bool { return validCard(s[a:b]) }},
	{label: "JWT", pattern: patJWT},
	{label: "API_KEY", pattern: patAPIKey},
	{label: "AWS_KEY", pattern: patAWSKey},
	{label: "BUSINESS_ID", pattern: patBusinessID, check: func(s string, a, b int) bool { return validBusinessID(s[a:b]) }},
	{label: "PRIVATE_KEY", pattern: patPrivateKey},
	{label: "SECRET", pattern: patSecret},
}

func init() {
	for i := range detectors {
		detectors[i].re = regexp.MustCompile(detectors[i].pattern)
	}
}

// DetectorLabels lists the labels Detect can find.
func DetectorLabels() []string {
	out := make([]string, len(detectors))
	for i, d := range detectors {
		out[i] = d.label
	}
	return out
}

// SQLPatterns returns the candidate pattern (RE2, valid in ClickHouse match) of each detector, by label. The
// pattern alone says nothing of the check.
func SQLPatterns() map[string]string {
	out := make(map[string]string, len(detectors))
	for _, d := range detectors {
		out[d.label] = d.pattern
	}
	return out
}

// Detect finds personal data in text: one hit per label, in the order of DetectorLabels. A label is Checked when
// at least one of its matches passed the check. The text is never kept.
func Detect(text string) []Hit {
	var hits []Hit
	for _, d := range detectors {
		found, checked := false, false
		for _, m := range d.re.FindAllStringIndex(text, -1) {
			found = true
			if d.check == nil || d.check(text, m[0], m[1]) {
				checked = true
				break
			}
		}
		if found {
			hits = append(hits, Hit{Label: d.label, Checked: checked})
		}
	}
	return hits
}

var tagLabel = regexp.MustCompile(`<([A-Z][A-Z0-9_]*)_[0-9]+>`)

// TagLabels returns the labels of the placeholder tags in text, in order of appearance, each once.
func TagLabels(text string) []string {
	var out []string
	seen := map[string]bool{}
	for _, m := range tagLabel.FindAllStringSubmatch(text, -1) {
		if !seen[m[1]] {
			seen[m[1]] = true
			out = append(out, m[1])
		}
	}
	return out
}

func digitsOf(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] >= '0' && s[i] <= '9' {
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

const hetuChecks = "0123456789ABCDEFHJKLMNPRSTUVWXY"

// validHetu: a real date, an individual number of 002 or more, and the check character (number mod 31).
func validHetu(s string) bool {
	if len(s) != 11 {
		return false
	}
	var year int
	switch c := s[6]; {
	case c == '+':
		year = 1800
	case c == '-' || (c >= 'U' && c <= 'Y'):
		year = 1900
	case c >= 'A' && c <= 'F':
		year = 2000
	default:
		return false
	}
	two := func(i int) int { return int(s[i]-'0')*10 + int(s[i+1]-'0') }
	day, month, yy := two(0), two(2), two(4)
	year += yy
	t := time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC)
	if month < 1 || month > 12 || t.Day() != day || int(t.Month()) != month {
		return false
	}
	individual := int(s[7]-'0')*100 + int(s[8]-'0')*10 + int(s[9]-'0')
	if individual < 2 {
		return false
	}
	n := 0
	for _, c := range s[:6] + s[7:10] {
		n = n*10 + int(c-'0')
	}
	return hetuChecks[n%31] == s[10]
}

// validBusinessID: Finnish Y-tunnus, weights 7 9 10 5 8 4 2 over the seven digits, check = 11 - sum mod 11.
func validBusinessID(s string) bool {
	if len(s) != 9 || s[7] != '-' {
		return false
	}
	sum := 0
	for i, w := range []int{7, 9, 10, 5, 8, 4, 2} {
		sum += int(s[i]-'0') * w
	}
	r := sum % 11
	if r == 1 {
		return false
	}
	want := 0
	if r != 0 {
		want = 11 - r
	}
	return int(s[8]-'0') == want
}

// ibanLengths is the length of the IBAN of each country of the IBAN registry. Other countries pass with 15 to 34.
var ibanLengths = map[string]int{
	"AD": 24, "AE": 23, "AL": 28, "AT": 20, "AZ": 28, "BA": 20, "BE": 16, "BG": 22, "BH": 22, "BR": 29, "BY": 28,
	"CH": 21, "CR": 22, "CY": 28, "CZ": 24, "DE": 22, "DK": 18, "DO": 28, "EE": 20, "EG": 29, "ES": 24, "FI": 18,
	"FO": 18, "FR": 27, "GB": 22, "GE": 22, "GI": 23, "GL": 18, "GR": 27, "GT": 28, "HR": 21, "HU": 28, "IE": 22,
	"IL": 23, "IQ": 23, "IS": 26, "IT": 27, "JO": 30, "KW": 30, "KZ": 20, "LB": 28, "LC": 32, "LI": 21, "LT": 20,
	"LU": 20, "LV": 21, "MC": 27, "MD": 24, "ME": 22, "MK": 19, "MR": 27, "MT": 31, "MU": 30, "NL": 18, "NO": 15,
	"PK": 24, "PL": 28, "PS": 29, "PT": 25, "QA": 29, "RO": 24, "RS": 22, "SA": 24, "SC": 31, "SE": 24, "SI": 19,
	"SK": 24, "SM": 27, "ST": 25, "SV": 28, "TL": 23, "TN": 24, "TR": 26, "UA": 29, "VA": 22, "VG": 24, "XK": 20,
}

// validIBAN: the registry length of the country (else 15 to 34 characters) and modulo 97.
func validIBAN(s string) bool {
	s = strings.ReplaceAll(s, " ", "")
	if len(s) < 15 || len(s) > 34 {
		return false
	}
	if n, ok := ibanLengths[s[:2]]; ok && n != len(s) {
		return false
	}
	rem := 0
	for _, c := range s[4:] + s[:4] {
		switch {
		case c >= '0' && c <= '9':
			rem = (rem*10 + int(c-'0')) % 97
		case c >= 'A' && c <= 'Z':
			rem = (rem*100 + int(c-'A') + 10) % 97
		default:
			return false
		}
	}
	return rem == 1
}

// validCard: 13 to 19 digits that pass the Luhn checksum.
func validCard(s string) bool {
	d := digitsOf(s)
	if len(d) < 13 || len(d) > 19 {
		return false
	}
	sum, double := 0, false
	for i := len(d) - 1; i >= 0; i-- {
		n := int(d[i] - '0')
		if double {
			if n *= 2; n > 9 {
				n -= 9
			}
		}
		sum += n
		double = !double
	}
	return sum%10 == 0
}

var (
	dateYMD = regexp.MustCompile(`^\d{4}[-./ ]\d{1,2}[-./ ]\d{1,2}$`)
	dateDMY = regexp.MustCompile(`^\d{1,2}[-./ ]\d{1,2}[-./ ]\d{4}$`)
)

func isAlnum(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// validPhone: 8 to 15 digits, not a date, and not part of a longer token with letters (a hash, a UUID).
func validPhone(s string, a, b int) bool {
	m := s[a:b]
	if n := len(digitsOf(m)); n < 8 || n > 15 {
		return false
	}
	if dateYMD.MatchString(m) || dateDMY.MatchString(m) {
		return false
	}
	lo, hi := a, b
	for lo > 0 && (isAlnum(s[lo-1]) || s[lo-1] == '-' || s[lo-1] == '_') {
		lo--
	}
	for hi < len(s) && (isAlnum(s[hi]) || s[hi] == '-' || s[hi] == '_') {
		hi++
	}
	// A letter inside the extended token (a hash, a UUID, an ID with a prefix) means this is not a phone number.
	if (lo < a || hi > b) && strings.ContainsAny(s[lo:hi], "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ") {
		return false
	}
	return true
}
