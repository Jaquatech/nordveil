// Package tags finds anonymization placeholders such as <EMAIL_1> in records.
package tags

import (
	"regexp"
	"sort"
)

// PlaceholderPattern is the placeholder regular expression (RE2, so ClickHouse reads it too). The anonymization
// check in core embeds it in SQL, so a later change to what counts as a placeholder is made here only.
const PlaceholderPattern = `<[A-Z][A-Z0-9_]*_[0-9]+>`

var (
	placeholder     = regexp.MustCompile(PlaceholderPattern)
	onlyPlaceholder = regexp.MustCompile(`^(?:\s*` + PlaceholderPattern + `\s*)+$`)
)

// Contains reports whether the text holds a placeholder.
func Contains(s string) bool { return placeholder.MatchString(s) }

// Only reports whether the text holds only one or more placeholders separated by whitespace.
func Only(s string) bool { return onlyPlaceholder.MatchString(s) }

// Extract returns unique placeholder tokens matched in s, in order of appearance. Non-tag text is never returned.
func Extract(s string) []string {
	matches := placeholder.FindAllString(s, -1)
	if len(matches) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(matches))
	out := make([]string, 0, len(matches))
	for _, m := range matches {
		if !seen[m] {
			seen[m] = true
			out = append(out, m)
		}
	}
	return out
}

// Fields returns the sorted paths of the fields that hold a placeholder, for example "customer.email".
func Fields(record map[string]any) []string {
	found := map[string]bool{}
	var walk func(path string, v any)
	walk = func(path string, v any) {
		switch value := v.(type) {
		case string:
			if Contains(value) {
				found[path] = true
			}
		case map[string]any:
			for key, child := range value {
				if path != "" {
					key = path + "." + key
				}
				walk(key, child)
			}
		case []any:
			for _, child := range value {
				walk(path, child)
			}
		}
	}
	walk("", record)
	out := make([]string, 0, len(found))
	for path := range found {
		out = append(out, path)
	}
	sort.Strings(out)
	return out
}
