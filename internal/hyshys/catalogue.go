// Package hyshys holds the HysHys rule catalogue (what every anonymization tag means) and detectors for the
// personal data that the default-on built-in rules find.
package hyshys

import (
	_ "embed"
	"encoding/json"
	"sort"
)

//go:embed labels.json
var labelsJSON []byte

// Rule is one HysHys rule of a label.
type Rule struct {
	Name       string   `json:"name"`
	Country    string   `json:"country"`
	Stage      string   `json:"stage"`
	DefaultOn  bool     `json:"defaultOn"`
	Confidence string   `json:"confidence"` // empty for a built-in rule
	Check      string   `json:"check"`
	Pattern    string   `json:"pattern"` // text, not always a regular expression
	Keywords   []string `json:"keywords"`
}

// Entry is one label (the word in a tag such as <EMAIL_1>) with its rules.
type Entry struct {
	Label     string   `json:"label"`
	Group     string   `json:"group"`
	Summary   string   `json:"summary"`
	UsedFor   string   `json:"usedFor"`
	Countries []string `json:"countries,omitempty"`
	DefaultOn bool     `json:"defaultOn"`
	Rules     []Rule   `json:"rules"`
}

type file struct {
	Source string  `json:"source"`
	Labels []Entry `json:"labels"`
}

var (
	loaded  file
	byLabel = map[string]Entry{}
)

func init() {
	if err := json.Unmarshal(labelsJSON, &loaded); err != nil {
		panic("hyshys: labels.json: " + err.Error())
	}
	sort.SliceStable(loaded.Labels, func(i, j int) bool {
		a, b := loaded.Labels[i], loaded.Labels[j]
		if a.Group != b.Group {
			return a.Group < b.Group
		}
		return a.Label < b.Label
	})
	for _, e := range loaded.Labels {
		byLabel[e.Label] = e
	}
}

// Source says where the catalogue comes from.
func Source() string { return loaded.Source }

// Catalogue returns every label, sorted by group and then label. The result is shared: do not change it.
func Catalogue() []Entry { return loaded.Labels }

// Lookup finds a label.
func Lookup(label string) (Entry, bool) {
	e, ok := byLabel[label]
	return e, ok
}
