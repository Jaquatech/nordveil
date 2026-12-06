package main

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Jaquatech/nordveil/internal/hyshys"
	"github.com/Jaquatech/nordveil/internal/schema"
	"github.com/Jaquatech/nordveil/internal/tags"
)

// Anonymization check: how many records hold placeholder tags (<EMAIL_1>) in the chosen fields.

const (
	anonMaxFields    = 20  // fields in one check
	anonMaxBuckets   = 400 // buckets in one chart; a finer bucket than this is made coarser
	anonMaxExpect    = 10  // expected tag types of one field
	anonMaxTagLabels = 30  // tag types listed per field in a result
	anonMaxLeaks     = 12  // possible personal data types listed per field in a result
	anonQueryTimeout = "60"
)

// anonLabelPattern finds the label of a tag: the group is greedy, so TAX_ID_PERSON is one label.
const anonLabelPattern = `<([A-Z][A-Z0-9_]*)_[0-9]+>`

// Codes of one field of one record, as the SQL below computes them.
const (
	codeMissing = 0
	codeOK      = 1
	codePartial = 2
	codeFailed  = 3
)

// codeNames maps a code to its name in the API.
var codeNames = []string{"missing", "ok", "partial", "failed"}

// anonRange is the date range of a check, on received_at: last (relative to the run) or fixed (from and/or to).
// No range at all (nil) is all time. A resolved range has a to time and may have no from.
type anonRange struct {
	Last *lastDef `json:"last,omitempty"`
	From *string  `json:"from"`
	To   *string  `json:"to"`
}

// anonDef is the definition of a check, as sent to the run route and stored in templates and saved results.
// Expect names, per chosen field, the tag types (HysHys labels) the field should hold; absent is any.
type anonDef struct {
	API    string              `json:"api"`
	Fields []string            `json:"fields"`
	Range  *anonRange          `json:"range"`
	Bucket string              `json:"bucket"`
	TZ     string              `json:"tz"`
	Expect map[string][]string `json:"expect,omitempty"`
}

// checkExpect checks the expected tag types against the chosen fields and the catalogue, and returns them
// without duplicates and without empty lists (an empty list means any tag type). Errors name fields and labels.
func checkExpect(expect map[string][]string, fields []string) (map[string][]string, error) {
	names := make([]string, 0, len(expect))
	for name := range expect {
		names = append(names, name)
	}
	slices.Sort(names)
	var out map[string][]string
	for _, name := range names {
		if !slices.Contains(fields, name) {
			return nil, badReport("expect: field %q is not one of the chosen fields", name)
		}
		var labels []string
		for _, label := range expect[name] {
			if _, ok := hyshys.Lookup(label); !ok {
				return nil, badReport("expect: field %q: tag type %q is not in the HysHys catalogue", name, label)
			}
			if !slices.Contains(labels, label) {
				labels = append(labels, label)
			}
		}
		if len(labels) > anonMaxExpect {
			return nil, badReport("expect: field %q: at most %d tag types", name, anonMaxExpect)
		}
		if len(labels) == 0 {
			continue
		}
		if out == nil {
			out = map[string][]string{}
		}
		out[name] = labels
	}
	return out, nil
}

// bucketOrder lists the time buckets from fine to coarse.
var bucketOrder = []string{"hour", "day", "week", "month"}

// anonPlan is a checked definition with its range resolved, and what the queries need.
type anonPlan struct {
	def   anonDef // range resolved: from (or null) and to
	loc   *time.Location
	qb    *queryBuilder
	where []string
	fps   []string // parameter placeholder of each field name
	codes []string // SQL of the code of each field, in definition order
	wrong []string // SQL of 1 when the value is only tags and some are not expected, else 0, per field
}

// checkAnonRange checks a range against the run time and returns its absolute bounds. A nil from is open.
// The upper bound is the given to, or now. Bounds are whole seconds only when now is.
func checkAnonRange(rg *anonRange, now time.Time, loc *time.Location) (from *time.Time, to time.Time, err error) {
	to = now
	if rg == nil {
		return nil, to, nil
	}
	fixed := rg.From != nil || rg.To != nil
	if fixed == (rg.Last != nil) {
		return nil, to, badReport("range: give either last, or from and/or to")
	}
	if rg.Last != nil {
		start, err := lastStart(now, loc, *rg.Last)
		if err != nil {
			return nil, to, err
		}
		return &start, to, nil
	}
	if rg.From != nil {
		t, err := time.Parse(time.RFC3339, *rg.From)
		if err != nil {
			return nil, to, badReport("range: from and to must be RFC 3339 times")
		}
		from = &t
	}
	if rg.To != nil {
		t, err := time.Parse(time.RFC3339, *rg.To)
		if err != nil {
			return nil, to, badReport("range: from and to must be RFC 3339 times")
		}
		to = t
	}
	if from != nil && from.After(to) {
		return nil, to, badReport("range: from is after to")
	}
	return from, to, nil
}

// buildAnon checks a definition against the released fields of its API and resolves its range at now.
// released is empty for an API that has never been released. Every error is a *reportError.
func buildAnon(def anonDef, released []schema.Field, now time.Time) (*anonPlan, error) {
	if len(released) == 0 {
		return nil, badReport("the API has no release yet")
	}
	now = now.UTC().Truncate(time.Second) // a saved definition says "to": a whole second keeps reruns identical
	if len(def.Fields) < 1 || len(def.Fields) > anonMaxFields {
		return nil, badReport("fields: choose 1 to %d fields", anonMaxFields)
	}
	declared := map[string]bool{}
	for _, f := range released {
		declared[f.Name] = true
	}
	seen := map[string]bool{}
	for _, name := range def.Fields {
		if !declared[name] {
			return nil, badReport("field %q is not a declared field of this API", name)
		}
		if seen[name] {
			return nil, badReport("field %q is chosen twice", name)
		}
		seen[name] = true
	}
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

	if def.Expect, err = checkExpect(def.Expect, def.Fields); err != nil {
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
	p := &anonPlan{def: def, loc: loc, qb: q}
	p.where = append(p.where, "api_slug = "+q.add(def.API))
	if from != nil {
		p.where = append(p.where, "received_at >= "+q.timeParam(*from))
	}
	p.where = append(p.where, "received_at < "+q.timeParam(to))
	for i, name := range def.Fields {
		fp := q.add(name)
		expect := ""
		if labels := def.Expect[name]; len(labels) > 0 {
			expect = q.addArray("expect"+strconv.Itoa(i), labels)
		}
		p.fps = append(p.fps, fp)
		p.codes = append(p.codes, anonCodeSQL(fp, expect))
		p.wrong = append(p.wrong, anonWrongSQL(fp, expect))
	}
	return p, nil
}

// escapeParam doubles the backslashes of a pattern: ClickHouse reads a String parameter as escaped text, where
// a single backslash starts an escape sequence (\b would become a backspace).
func escapeParam(s string) string { return strings.ReplaceAll(s, `\`, `\\`) }

// addArray adds a list of strings as an Array(String) parameter with the given name.
func (q *queryBuilder) addArray(name string, values []string) string {
	quote := strings.NewReplacer(`\`, `\\`, `'`, `\'`)
	items := make([]string, len(values))
	for i, v := range values {
		items[i] = "'" + quote.Replace(v) + "'"
	}
	q.values["param_"+name] = "[" + strings.Join(items, ",") + "]"
	return "{" + name + ":Array(String)}"
}

func ptr[T any](v T) *T { return &v }

// timeParam is a UTC time as a parameter, read by ClickHouse as a DateTime64.
func (q *queryBuilder) timeParam(t time.Time) string {
	return "toDateTime64(" + q.add(clockTime(t)) + ", 3, 'UTC')"
}

// anonCodeTemplate classifies one field of a record: 0 missing (absent, null or empty), 1 ok (only tags, and
// every tag of an expected type when the field has an expected list), 2 partial (a tag and other text, or only
// tags where some type is not expected), 3 failed (no tag; a value that is not a string is failed).
// JSONExtractString decodes escapes such as <, so the match sees the real text.
const anonCodeTemplate = `multiIf(
NOT JSONHas(raw, @F@) OR JSONType(raw, @F@) = 'Null' OR (JSONType(raw, @F@) = 'String' AND trimBoth(JSONExtractString(raw, @F@)) = ''), 0,
JSONType(raw, @F@) = 'String' AND match(JSONExtractString(raw, @F@), '^\\s*(@TAG@\\s*)+$'), @ONLY@,
JSONType(raw, @F@) = 'String' AND match(JSONExtractString(raw, @F@), '@TAG@'), 2,
3)`

// anonOnlyTags is the condition that a field holds only tags.
const anonOnlyTags = `JSONType(raw, @F@) = 'String' AND match(JSONExtractString(raw, @F@), '^\\s*(@TAG@\\s*)+$')`

// anonExpected is true when every tag in the field has a label of the expected list (an Array(String) placeholder).
const anonExpected = `arrayAll(l -> has(@E@, l), extractAll(JSONExtractString(raw, @F@), '` + anonLabelPattern + `'))`

// anonSQL fills in the field name placeholder fp, and the expected list placeholder expect ("" for any tag type).
func anonSQL(template, fp, expect string) string {
	only := "1"
	if expect != "" {
		only = "if(" + anonExpected + ", 1, 2)"
	}
	filled := strings.Replace(template, "@ONLY@", only, 1)
	return strings.NewReplacer("@F@", fp, "@E@", expect, "@TAG@", tags.PlaceholderPattern).Replace(filled)
}

// anonCodeSQL is the code of the field named by the parameter placeholder fp.
func anonCodeSQL(fp, expect string) string { return anonSQL(anonCodeTemplate, fp, expect) }

// anonWrongSQL is 1 when the field holds only tags and some tag is not of an expected type; always 0 without an
// expected list.
func anonWrongSQL(fp, expect string) string {
	if expect == "" {
		return "0"
	}
	return "toUInt8(" + anonSQL(anonOnlyTags+" AND NOT "+anonExpected, fp, expect) + ")"
}

// recordStatus is the status of a record from the array cs of its field codes: all missing is missing, else any
// failed is failed, else any partial or missing is partial, else ok. The result uses the same codes.
const recordStatus = `multiIf(arrayAll(x -> x = 0, cs), 0, has(cs, 3), 3, arrayExists(x -> x = 0 OR x = 2, cs), 2, 1)`

// inner is the scan: one row per matching record with its field codes c0, c1, ... and its status st.
// extra adds conditions to the plan's own.
func (p *anonPlan) inner(withRaw bool, extra []string) string {
	cols := []string{"received_at", "record_id"}
	if withRaw {
		cols = append(cols, "raw")
	}
	names := make([]string, len(p.codes))
	for i, code := range p.codes {
		names[i] = "c" + strconv.Itoa(i)
		cols = append(cols, code+" AS "+names[i])
		if !withRaw {
			cols = append(cols, p.wrong[i]+" AS w"+strconv.Itoa(i))
		}
	}
	cols = append(cols, "["+strings.Join(names, ", ")+"] AS cs", recordStatus+" AS st")
	where := append(slices.Clone(p.where), extra...)
	return "SELECT " + strings.Join(cols, ", ") + " FROM records WHERE " + strings.Join(where, " AND ")
}

// params returns the time limit and the parameters that sql names.
func (p *anonPlan) params(sql string) map[string]string {
	out := paramsFor(sql, p.qb.values)
	out["max_execution_time"] = anonQueryTimeout
	return out
}

// spanSQL counts the matching records and finds the first and last time, in milliseconds.
func (p *anonPlan) spanSQL() string {
	return "SELECT toString(count()) AS cnt, toString(toUnixTimestamp64Milli(min(received_at))) AS first, " +
		"toString(toUnixTimestamp64Milli(max(received_at))) AS last FROM records WHERE " +
		strings.Join(p.where, " AND ") + " FORMAT JSONEachRow"
}

// bucketStartSQL is the start of the bucket of received_at as a Unix time, aligned in the time zone.
func (p *anonPlan) bucketStartSQL(bucket string) string {
	tz := p.qb.add(p.def.TZ)
	local := "toTimeZone(received_at, " + tz + ")"
	var start string
	switch bucket {
	case "hour":
		start = "toStartOfHour(" + local + ")"
	case "day":
		start = "toStartOfDay(" + local + ")"
	case "week":
		start = "toStartOfWeek(" + local + ", 1)"
	default:
		start = "toStartOfMonth(" + local + ")"
	}
	return "toUnixTimestamp(toDateTime(" + start + ", " + tz + "))"
}

// seriesSQL counts per bucket, in one pass: record statuses and the four counts of each field.
// Columns: b (bucket start, Unix seconds), t (total), r0..r3 (record status codes), f<i>_<code>, and w<i> (values
// of field i that are only tags with an unexpected type).
func (p *anonPlan) seriesSQL(bucket string) string {
	start := p.bucketStartSQL(bucket) // numeric; grouped and sorted as a number, output only as text
	cols := []string{"toString(" + start + ") AS b", "toString(count()) AS t"}
	for code := range codeNames {
		cols = append(cols, fmt.Sprintf("toString(countIf(st = %d)) AS r%d", code, code))
	}
	for i := range p.codes {
		for code := range codeNames {
			cols = append(cols, fmt.Sprintf("toString(countIf(c%d = %d)) AS f%d_%d", i, code, i, code))
		}
		cols = append(cols, fmt.Sprintf("toString(countIf(w%d = 1)) AS w%d", i, i))
	}
	return "SELECT " + strings.Join(cols, ", ") + " FROM (" + p.inner(false, nil) +
		") GROUP BY " + start + " ORDER BY " + start + " FORMAT JSONEachRow"
}

// Kinds of a row of the tags query.
const (
	kindTag  = 1 // a tag label found in an ok or partial value
	kindLeak = 2 // a detector whose pattern matches a failed or partial value
)

// tagsSQL counts, in one pass over the matching records, per field and kind (tag or leak) and label, how many
// records have it: the tag labels in ok and partial values, and the detectors whose candidate pattern matches a
// partial or failed value (with the tags taken out). Labels and patterns are parameters. The most frequent
// anonMaxTagLabels rows per field and kind are kept. Columns: fi (field position), kd (kind), lb (label), n.
func (p *anonPlan) tagsSQL() string {
	q := p.qb
	detectors := hyshys.DetectorLabels()
	patterns := hyshys.SQLPatterns()
	var scan, perField []string
	for i := range p.codes {
		c, s := "c"+strconv.Itoa(i), "s"+strconv.Itoa(i)
		scan = append(scan, c, "JSONExtractString(raw, "+p.fps[i]+") AS "+s)
		leaks := make([]string, len(detectors))
		for j, label := range detectors {
			leaks[j] = fmt.Sprintf("if(%s IN (2, 3) AND match(%s, %s), %s, '')", c,
				"replaceRegexpAll("+s+", '"+tags.PlaceholderPattern+"', ' ')", q.add(escapeParam(patterns[label])), q.add(label))
		}
		perField = append(perField, fmt.Sprintf(
			"arrayMap(l -> (toUInt8(%[1]d), toUInt8(%[2]d), l), if(%[3]s IN (1, 2), arrayDistinct(extractAll(%[4]s, '%[5]s')), [])), "+
				"arrayMap(x -> (toUInt8(%[1]d), toUInt8(%[6]d), x), arrayFilter(x -> x != '', [%[7]s]))",
			i, kindTag, c, s, anonLabelPattern, kindLeak, strings.Join(leaks, ", ")))
	}
	return "SELECT toString(t.1) AS fi, toString(t.2) AS kd, toString(t.3) AS lb, toString(count()) AS n FROM (" +
		"SELECT arrayJoin(arrayConcat(" + strings.Join(perField, ", ") + ")) AS t FROM (" +
		"SELECT " + strings.Join(scan, ", ") + " FROM (" + p.inner(true, nil) + "))) " +
		"GROUP BY t.1, t.2, t.3 ORDER BY t.1, t.2, count() DESC, t.3 LIMIT " + strconv.Itoa(anonMaxTagLabels) +
		" BY t.1, t.2 FORMAT JSONEachRow"
}

// recordsFilter says which records to list: those whose status (or the status of one field) is status.
type recordsFilter struct {
	status     string
	field      string // "" for the record status
	from, to   *time.Time
	limit, off int
}

// recordsSQL returns the list query and the count query of a filter. The field is picked by its position
// in the definition, so its name is never in the SQL; the numbers are checked integers.
func (p *anonPlan) recordsSQL(f recordsFilter) (list, count string) {
	var extra []string
	if f.from != nil {
		extra = append(extra, "received_at >= "+p.qb.timeParam(*f.from))
	}
	if f.to != nil {
		extra = append(extra, "received_at < "+p.qb.timeParam(*f.to))
	}
	col := "st"
	if f.field != "" {
		col = "c" + strconv.Itoa(slices.Index(p.def.Fields, f.field))
	}
	cond := fmt.Sprintf("%s = %d", col, slices.Index(codeNames, f.status))
	inner := p.inner(true, extra)
	cols := []string{"toString(record_id) AS id", "toString(toUnixTimestamp64Milli(received_at)) AS ms", "toString(st) AS rst", "toString(raw) AS raw"}
	for i := range p.codes {
		cols = append(cols, fmt.Sprintf("toString(c%d) AS fc%d", i, i))
	}
	list = "SELECT " + strings.Join(cols, ", ") + " FROM (" + inner + ") WHERE " + cond +
		" ORDER BY received_at DESC, record_id DESC LIMIT " + strconv.Itoa(f.limit) + " OFFSET " + strconv.Itoa(f.off) +
		" FORMAT JSONEachRow"
	count = "SELECT toString(count()) AS cnt FROM (" + p.inner(false, extra) + ") WHERE " + cond + " FORMAT JSONEachRow"
	return list, count
}

// bucketCount is how many buckets of the size cover the time from first to last.
func bucketCount(bucket string, first, last time.Time, loc *time.Location) int {
	span := last.Sub(first)
	switch bucket {
	case "hour":
		return int(span/time.Hour) + 1
	case "day":
		return int(span/(24*time.Hour)) + 1
	case "week":
		return int(span/(7*24*time.Hour)) + 1
	}
	a, b := first.In(loc), last.In(loc)
	return (b.Year()-a.Year())*12 + int(b.Month()) - int(a.Month()) + 1
}

// autoBucket is the bucket for a span: up to 48 hours an hour, up to 92 days a day, up to 2 years a week,
// longer a month.
func autoBucket(span time.Duration) string {
	switch {
	case span <= 48*time.Hour:
		return "hour"
	case span <= 92*24*time.Hour:
		return "day"
	case span <= 2*365*24*time.Hour:
		return "week"
	}
	return "month"
}

// chooseBucket picks the bucket for the first and last record time: the requested one, or the automatic one.
// A bucket that would give more than anonMaxBuckets buckets is made coarser until it fits (or is a month).
func chooseBucket(requested string, first, last time.Time, loc *time.Location) string {
	bucket := requested
	if bucket == "" || bucket == "auto" {
		bucket = autoBucket(last.Sub(first))
	}
	for i := slices.Index(bucketOrder, bucket); i < len(bucketOrder)-1 && bucketCount(bucketOrder[i], first, last, loc) > anonMaxBuckets; i++ {
		bucket = bucketOrder[i+1]
	}
	return bucket
}

// bucketEnd is the start of the bucket after the one that starts at start, in loc.
func bucketEnd(start time.Time, bucket string, loc *time.Location) time.Time {
	y, m, d := start.In(loc).Date()
	switch bucket {
	case "hour":
		return start.Add(time.Hour)
	case "day":
		return time.Date(y, m, d+1, 0, 0, 0, 0, loc)
	case "week":
		return time.Date(y, m, d+7, 0, 0, 0, 0, loc)
	}
	return time.Date(y, m+1, 1, 0, 0, 0, 0, loc)
}

// bucketLabel names a bucket by its start in loc.
func bucketLabel(start time.Time, bucket string, loc *time.Location) string {
	t := start.In(loc)
	switch bucket {
	case "hour":
		return t.Format("2006-01-02 15:00")
	case "month":
		return t.Format("2006-01")
	}
	return t.Format("2006-01-02")
}
