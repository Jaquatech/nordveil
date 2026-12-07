package main

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Jaquatech/nordveil/internal/schema"
	"github.com/Jaquatech/nordveil/internal/tags"
)

// Data quality check: per-field rules over the stored records of an API in a time range. Sibling of the
// anonymization check (anon_query.go); ranges, buckets and time zones are the same.

const (
	dqMaxRules      = 30        // fields with rules in one check
	dqMaxUnique     = 3         // fields with a unique rule in one check
	dqMaxPattern    = 200       // characters in a pattern
	dqMaxAllowed    = 50        // values in an allowed list
	dqMaxAllowedLen = 100       // characters in one allowed value
	dqMaxLength     = 1_000_000 // largest minLength and maxLength
	dqFutureMinutes = 5         // a datetime may be this much after received_at
	dqQueryTimeout  = "60"
)

// Codes of one field of one record, as the SQL computes them, and their names in the API.
const (
	dqOK      = 0
	dqInvalid = 1
	dqMissing = 2
	dqSkipped = 3
)

var dqCodeNames = []string{"ok", "invalid", "missing", "skipped"}

// dqCheckNames are the names of the checks, in bit order: check j is bit 1<<j of a field's failure mask.
var dqCheckNames = []string{"type", "min", "max", "minLength", "maxLength", "pattern", "allowed", "duplicate", "future", "tooOld"}

const (
	bitType = iota
	bitMin
	bitMax
	bitMinLength
	bitMaxLength
	bitPattern
	bitAllowed
	bitDuplicate
	bitFuture
	bitTooOld
)

// dqRule is what one field must satisfy. A false or absent rule is not checked.
type dqRule struct {
	Required  bool     `json:"required,omitempty"`
	Type      bool     `json:"type,omitempty"`
	Min       *float64 `json:"min,omitempty"`
	Max       *float64 `json:"max,omitempty"`
	MinLength *int     `json:"minLength,omitempty"`
	MaxLength *int     `json:"maxLength,omitempty"`
	Pattern   *string  `json:"pattern,omitempty"`
	Allowed   []string `json:"allowed,omitempty"`
	Unique    bool     `json:"unique,omitempty"`
	NotFuture bool     `json:"notFuture,omitempty"`
	NotBefore *string  `json:"notBefore,omitempty"`
}

// set is true when the rule holds at least one rule.
func (r dqRule) set() bool {
	return r.Required || r.Type || r.Min != nil || r.Max != nil || r.MinLength != nil || r.MaxLength != nil ||
		r.Pattern != nil || r.Allowed != nil || r.Unique || r.NotFuture || r.NotBefore != nil
}

// typeChecked: the type is checked when asked for, and always where the other rules need a value of the type.
func (r dqRule) typeChecked() bool {
	return r.Type || r.Min != nil || r.Max != nil || r.NotFuture || r.NotBefore != nil
}

// dqDef is the definition of a check, as sent to the run route and stored in templates and saved results.
// Range, bucket and tz are the anonymization check's.
type dqDef struct {
	API    string            `json:"api"`
	Rules  map[string]dqRule `json:"rules"`
	Range  *anonRange        `json:"range"`
	Bucket string            `json:"bucket"`
	TZ     string            `json:"tz"`
}

// checkDQRule checks one field's rule against the field's type and returns it cleaned (no repeated allowed
// values). Errors name the field, never a value.
func checkDQRule(name, typ string, r dqRule) (dqRule, error) {
	bad := func(format string, args ...any) error {
		return badReport("rules: field %q: "+format, append([]any{name}, args...)...)
	}
	if !r.set() {
		return r, bad("give at least one rule")
	}
	if (r.Min != nil || r.Max != nil) && !isNumeric(typ) {
		return r, bad("min and max only apply to number, integer and decimal fields")
	}
	if (r.MinLength != nil || r.MaxLength != nil || r.Pattern != nil || r.Allowed != nil) && typ != "string" {
		return r, bad("minLength, maxLength, pattern and allowed only apply to string fields")
	}
	if (r.NotFuture || r.NotBefore != nil) && typ != "datetime" {
		return r, bad("notFuture and notBefore only apply to datetime fields")
	}
	if r.Unique && typ != "string" && typ != "integer" {
		return r, bad("unique only applies to string and integer fields")
	}
	if r.Min != nil && r.Max != nil && *r.Min > *r.Max {
		return r, bad("min is above max")
	}
	for _, v := range []*float64{r.Min, r.Max} {
		if v != nil && (math.IsNaN(*v) || math.IsInf(*v, 0)) {
			return r, bad("min and max must be finite numbers")
		}
	}
	for _, v := range []*int{r.MinLength, r.MaxLength} {
		if v != nil && (*v < 0 || *v > dqMaxLength) {
			return r, bad("minLength and maxLength must be 0 to %d", dqMaxLength)
		}
	}
	if r.MinLength != nil && r.MaxLength != nil && *r.MinLength > *r.MaxLength {
		return r, bad("minLength is above maxLength")
	}
	if r.Pattern != nil {
		if utf8.RuneCountInString(*r.Pattern) > dqMaxPattern {
			return r, bad("pattern is longer than %d characters", dqMaxPattern)
		}
		if _, err := regexp.Compile(*r.Pattern); err != nil {
			return r, bad("pattern is not a valid regular expression")
		}
	}
	if r.Allowed != nil {
		if len(r.Allowed) < 1 || len(r.Allowed) > dqMaxAllowed {
			return r, bad("allowed takes 1 to %d values", dqMaxAllowed)
		}
		var values []string
		for _, v := range r.Allowed {
			if utf8.RuneCountInString(v) > dqMaxAllowedLen {
				return r, bad("an allowed value is longer than %d characters", dqMaxAllowedLen)
			}
			if !slices.Contains(values, v) {
				values = append(values, v)
			}
		}
		r.Allowed = values
	}
	if r.NotBefore != nil {
		if _, err := time.Parse(time.RFC3339, *r.NotBefore); err != nil {
			return r, bad("notBefore must be an RFC 3339 time")
		}
	}
	return r, nil
}

// dqPlan is a checked definition with its range resolved, and what the queries need.
type dqPlan struct {
	def    dqDef // range resolved: from (or null) and to
	loc    *time.Location
	qb     *queryBuilder
	where  []string
	names  []string // fields with rules, in the order the API declares them
	fields []dqFieldSQL
}

// dqFieldSQL is the SQL of one field: missing and tag conditions, the failure mask (bits of dqCheckNames) and the
// code (dqOK to dqSkipped). bits lists the checks the field has.
type dqFieldSQL struct {
	missing, tag, mask, code string
	bits                     []int
}

// buildDQ checks a definition against the released fields of its API and resolves its range at now.
// released is empty for an API that has never been released. Every error is a *reportError.
func buildDQ(def dqDef, released []schema.Field, now time.Time) (*dqPlan, error) {
	if len(released) == 0 {
		return nil, badReport("the API has no release yet")
	}
	now = now.UTC().Truncate(time.Second) // a saved definition says "to": a whole second keeps reruns identical
	if len(def.Rules) < 1 || len(def.Rules) > dqMaxRules {
		return nil, badReport("rules: choose 1 to %d fields", dqMaxRules)
	}
	types := map[string]string{}
	for _, f := range released {
		types[f.Name] = f.Type
	}
	var given []string
	for name := range def.Rules {
		given = append(given, name)
	}
	slices.Sort(given)
	clean := map[string]dqRule{}
	unique := 0
	for _, name := range given {
		typ, ok := types[name]
		if !ok {
			return nil, badReport("field %q is not a declared field of this API", name)
		}
		r, err := checkDQRule(name, typ, def.Rules[name])
		if err != nil {
			return nil, err
		}
		if r.Unique {
			unique++
		}
		clean[name] = r
	}
	if unique > dqMaxUnique {
		return nil, badReport("rules: unique is allowed on at most %d fields", dqMaxUnique)
	}
	def.Rules = clean

	if def.Bucket == "" {
		def.Bucket = "auto"
	}
	if def.Bucket != "auto" && !slices.Contains(bucketOrder, def.Bucket) {
		return nil, badReport("bucket must be auto, hour, day, week or month")
	}
	if def.TZ == "" {
		def.TZ = "UTC"
	}
	if def.TZ == "Local" {
		return nil, badReport("tz: unknown time zone")
	}
	loc, err := time.LoadLocation(def.TZ)
	if err != nil {
		return nil, badReport("tz: unknown time zone")
	}
	from, to, err := checkAnonRange(def.Range, now, loc)
	if err != nil {
		return nil, err
	}
	resolved := &anonRange{To: ptr(to.UTC().Format(time.RFC3339Nano))}
	if def.Range != nil && def.Range.To != nil {
		resolved.To = def.Range.To
	}
	if from != nil {
		resolved.From = ptr(from.UTC().Format(time.RFC3339Nano))
		if def.Range.From != nil {
			resolved.From = def.Range.From
		}
	}
	def.Range = resolved

	q := &queryBuilder{values: map[string]string{}}
	p := &dqPlan{def: def, loc: loc, qb: q}
	p.where = append(p.where, "api_slug = "+q.add(def.API))
	if from != nil {
		p.where = append(p.where, "received_at >= "+q.timeParam(*from))
	}
	p.where = append(p.where, "received_at < "+q.timeParam(to))
	for _, f := range released { // declared order
		if _, ok := clean[f.Name]; ok {
			p.names = append(p.names, f.Name)
		}
	}
	for i, name := range p.names {
		p.fields = append(p.fields, p.fieldSQL(i, name, types[name], clean[name]))
	}
	return p, nil
}

// addAs adds a value as a parameter of the given ClickHouse type. A String is escaped: ClickHouse reads it as
// escaped text, where a backslash, a tab or a line break has a meaning.
func (q *queryBuilder) addAs(v, typ string) string {
	name := "p" + strconv.Itoa(q.n)
	q.n++
	if typ == "String" {
		v = strings.NewReplacer(`\`, `\\`, "\t", `\t`, "\n", `\n`, "\r", `\r`).Replace(v)
	}
	q.values["param_"+name] = v
	return "{" + name + ":" + typ + "}"
}

// addStrings adds a list of strings as an Array(String) parameter.
func (q *queryBuilder) addStrings(values []string) string {
	quote := strings.NewReplacer(`\`, `\\`, `'`, `\'`, "\t", `\t`, "\n", `\n`, "\r", `\r`)
	items := make([]string, len(values))
	for i, v := range values {
		items[i] = "'" + quote.Replace(v) + "'"
	}
	name := "p" + strconv.Itoa(q.n)
	q.n++
	q.values["param_"+name] = "[" + strings.Join(items, ",") + "]"
	return "{" + name + ":Array(String)}"
}

// dqDatetimePattern is an RFC 3339 time, as internal/schema reads a datetime. Fixed text, written without braces.
const dqDatetimePattern = `^[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9](\\.[0-9]+)?(Z|[+-][0-9][0-9]:[0-9][0-9])$`

// dqTagPattern is true for a string of only placeholder tags (the anonymization check's pattern).
const dqTagPattern = `^\\s*(` + tags.PlaceholderPattern + `\\s*)+$`

// dqTypeSQL is true when the JSON value of the field, named by the parameter placeholder fp, has the schema type
// (the meaning of internal/schema: datetime is an RFC 3339 string, integer has no fraction).
func dqTypeSQL(typ, fp string) string {
	kind := "JSONType(raw, " + fp + ")"
	text := "JSONExtractString(raw, " + fp + ")"
	switch typ {
	case "string":
		return kind + " = 'String'"
	case "boolean":
		return kind + " = 'Bool'"
	case "integer":
		return kind + " IN ('Int64', 'UInt64')"
	case "datetime":
		return "(" + kind + " = 'String' AND match(" + text + ", '" + dqDatetimePattern + "') AND " +
			"parseDateTime64BestEffortOrNull(" + text + ", 3, 'UTC') IS NOT NULL)"
	}
	return kind + " IN ('Int64', 'UInt64', 'Double')" // number and decimal
}

// fieldSQL builds the SQL of field number i. The field name, patterns, values and times are parameters.
func (p *dqPlan) fieldSQL(i int, name, typ string, r dqRule) dqFieldSQL {
	q := p.qb
	fp := q.add(name)
	kind := "JSONType(raw, " + fp + ")"
	isStr := kind + " = 'String'"
	text := "JSONExtractString(raw, " + fp + ")"
	m, g, k := "m"+strconv.Itoa(i), "g"+strconv.Itoa(i), "k"+strconv.Itoa(i)
	f := dqFieldSQL{
		missing: "(NOT JSONHas(raw, " + fp + ") OR " + kind + " = 'Null' OR (" + isStr + " AND trimBoth(" + text + ") = ''))",
		tag:     "(" + isStr + " AND match(" + text + ", '" + dqTagPattern + "'))",
	}
	native := dqTypeSQL(typ, fp)
	runs := "1"
	if r.typeChecked() {
		runs = native // nothing else is checked on a value of the wrong type
	}
	var terms []string
	add := func(bit int, cond string) {
		terms = append(terms, fmt.Sprintf("toUInt8(ifNull(%s, 0)) * %d", cond, 1<<bit))
		f.bits = append(f.bits, bit)
	}
	if r.typeChecked() {
		add(bitType, "NOT "+native)
	}
	if r.Min != nil {
		add(bitMin, runs+" AND JSONExtractFloat(raw, "+fp+") < "+q.addAs(strconv.FormatFloat(*r.Min, 'f', -1, 64), "Float64"))
	}
	if r.Max != nil {
		add(bitMax, runs+" AND JSONExtractFloat(raw, "+fp+") > "+q.addAs(strconv.FormatFloat(*r.Max, 'f', -1, 64), "Float64"))
	}
	// String rules read the value as text: a value that is not a string fails them.
	if r.MinLength != nil {
		add(bitMinLength, runs+" AND (NOT "+isStr+" OR lengthUTF8("+text+") < "+q.addAs(strconv.Itoa(*r.MinLength), "UInt32")+")")
	}
	if r.MaxLength != nil {
		add(bitMaxLength, runs+" AND (NOT "+isStr+" OR lengthUTF8("+text+") > "+q.addAs(strconv.Itoa(*r.MaxLength), "UInt32")+")")
	}
	if r.Pattern != nil {
		add(bitPattern, runs+" AND (NOT "+isStr+" OR NOT match("+text+", "+q.addAs(*r.Pattern, "String")+"))")
	}
	if r.Allowed != nil {
		add(bitAllowed, runs+" AND (NOT "+isStr+" OR NOT has("+q.addStrings(r.Allowed)+", "+text+"))")
	}
	if r.Unique {
		key := text
		if typ == "integer" {
			key = "toString(JSONExtractInt(raw, " + fp + "))"
		}
		// Only values of the right type that are not missing or tags are compared.
		candidate := "NOT " + f.missing + " AND NOT " + f.tag + " AND " + native
		dups := "SELECT " + key + " FROM records WHERE " + strings.Join(p.where, " AND ") + " AND " + candidate +
			" GROUP BY " + key + " HAVING count() > 1"
		add(bitDuplicate, "if("+candidate+", "+key+" IN ("+dups+"), 0)")
	}
	if r.NotFuture {
		add(bitFuture, runs+" AND parseDateTime64BestEffortOrNull("+text+", 3, 'UTC') > addMinutes(received_at, "+strconv.Itoa(dqFutureMinutes)+")")
	}
	if r.NotBefore != nil {
		t, _ := time.Parse(time.RFC3339, *r.NotBefore) // checked
		add(bitTooOld, runs+" AND parseDateTime64BestEffortOrNull("+text+", 3, 'UTC') < "+q.timeParam(t))
	}
	f.mask = "toUInt16(0)"
	if len(terms) > 0 {
		f.mask = "if(NOT " + m + " AND NOT " + g + ", toUInt16(" + strings.Join(terms, " + ") + "), toUInt16(0))"
	}
	missingCode := "0" // a missing value of a field that is not required is fine
	if r.Required {
		missingCode = strconv.Itoa(dqMissing)
	}
	f.code = fmt.Sprintf("multiIf(%s, %s, %s, %d, %s > 0, %d, %d)", m, missingCode, g, dqSkipped, k, dqInvalid, dqOK)
	return f
}

// dqRecordStatus is the status of a record from the array cs of its field codes: invalid if any field is invalid,
// else missing if any is missing, else ok. Same codes as a field's.
const dqRecordStatus = `multiIf(has(cs, 1), 1, has(cs, 2), 2, 0)`

// inner is the scan: one row per matching record with, per field, m (missing), g (tag only), k (failure mask)
// and c (code), then cs and the record status st. extra adds conditions to the plan's own.
func (p *dqPlan) inner(withRaw bool, extra []string) string {
	cols := []string{"received_at", "record_id"}
	if withRaw {
		cols = append(cols, "raw")
	}
	codes := make([]string, len(p.fields))
	for i, f := range p.fields {
		n := strconv.Itoa(i)
		codes[i] = "c" + n
		cols = append(cols, f.missing+" AS m"+n, f.tag+" AS g"+n, f.mask+" AS k"+n, f.code+" AS c"+n)
	}
	cols = append(cols, "["+strings.Join(codes, ", ")+"] AS cs", dqRecordStatus+" AS st")
	where := append(slices.Clone(p.where), extra...)
	return "SELECT " + strings.Join(cols, ", ") + " FROM records WHERE " + strings.Join(where, " AND ")
}

// params returns the time limit and the parameters that sql names.
func (p *dqPlan) params(sql string) map[string]string {
	out := paramsFor(sql, p.qb.values)
	out["max_execution_time"] = dqQueryTimeout
	return out
}

// spanSQL counts the matching records and finds the first and last time, in milliseconds.
func (p *dqPlan) spanSQL() string {
	return "SELECT toString(count()) AS cnt, toString(toUnixTimestamp64Milli(min(received_at))) AS first, " +
		"toString(toUnixTimestamp64Milli(max(received_at))) AS last FROM records WHERE " +
		strings.Join(p.where, " AND ") + " FORMAT JSONEachRow"
}

// seriesSQL counts per bucket, in one pass. Columns: b (bucket start, Unix seconds), t (total), r0..r2 (record
// status codes), f<i>_<code> (the four codes of field i) and x<i>_<bit> (values of field i that failed a check).
func (p *dqPlan) seriesSQL(bucket string) string {
	// The bucket start is the anonymization check's: it only needs the query builder and the time zone.
	start := (&anonPlan{def: anonDef{TZ: p.def.TZ}, qb: p.qb}).bucketStartSQL(bucket)
	cols := []string{"toString(" + start + ") AS b", "toString(count()) AS t"}
	for code := range dqCodeNames[:3] {
		cols = append(cols, fmt.Sprintf("toString(countIf(st = %d)) AS r%d", code, code))
	}
	for i, f := range p.fields {
		for code := range dqCodeNames {
			cols = append(cols, fmt.Sprintf("toString(countIf(c%d = %d)) AS f%d_%d", i, code, i, code))
		}
		for _, bit := range f.bits {
			cols = append(cols, fmt.Sprintf("toString(countIf(bitAnd(k%d, %d) > 0)) AS x%d_%d", i, 1<<bit, i, bit))
		}
	}
	return "SELECT " + strings.Join(cols, ", ") + " FROM (" + p.inner(false, nil) +
		") GROUP BY " + start + " ORDER BY " + start + " FORMAT JSONEachRow"
}

// recordsSQL returns the list query and the count query of a filter. The field is picked by its position in
// the plan, so its name is never in the SQL; the numbers are checked integers.
func (p *dqPlan) recordsSQL(f recordsFilter) (list, count string) {
	var extra []string
	if f.from != nil {
		extra = append(extra, "received_at >= "+p.qb.timeParam(*f.from))
	}
	if f.to != nil {
		extra = append(extra, "received_at < "+p.qb.timeParam(*f.to))
	}
	col := "st"
	if f.field != "" {
		col = "c" + strconv.Itoa(slices.Index(p.names, f.field))
	}
	cond := fmt.Sprintf("%s = %d", col, slices.Index(dqCodeNames, f.status))
	cols := []string{"toString(record_id) AS id", "toString(toUnixTimestamp64Milli(received_at)) AS ms", "toString(st) AS rst", "toString(raw) AS raw"}
	for i := range p.fields {
		cols = append(cols, fmt.Sprintf("toString(c%d) AS fc%d", i, i), fmt.Sprintf("toString(k%d) AS fk%d", i, i))
	}
	list = "SELECT " + strings.Join(cols, ", ") + " FROM (" + p.inner(true, extra) + ") WHERE " + cond +
		" ORDER BY received_at DESC, record_id DESC LIMIT " + strconv.Itoa(f.limit) + " OFFSET " + strconv.Itoa(f.off) +
		" FORMAT JSONEachRow"
	count = "SELECT toString(count()) AS cnt FROM (" + p.inner(false, extra) + ") WHERE " + cond + " FORMAT JSONEachRow"
	return list, count
}

// dqChecksOf lists the names of the checks set in a failure mask, in bit order. Never nil.
func dqChecksOf(mask int) []string {
	out := []string{}
	for bit, name := range dqCheckNames {
		if mask&(1<<bit) != 0 {
			out = append(out, name)
		}
	}
	return out
}
