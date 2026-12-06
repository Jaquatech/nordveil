package main

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Jaquatech/nordveil/internal/schema"
	"github.com/Jaquatech/nordveil/internal/tags"
)

// Anonymization check: how many records hold placeholder tags (<EMAIL_1>) in the chosen fields.

const (
	anonMaxFields    = 20  // fields in one check
	anonMaxBuckets   = 400 // buckets in one chart; a finer bucket than this is made coarser
	anonQueryTimeout = "60"
)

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
type anonDef struct {
	API    string     `json:"api"`
	Fields []string   `json:"fields"`
	Range  *anonRange `json:"range"`
	Bucket string     `json:"bucket"`
	TZ     string     `json:"tz"`
}

// bucketOrder lists the time buckets from fine to coarse.
var bucketOrder = []string{"hour", "day", "week", "month"}

// anonPlan is a checked definition with its range resolved, and what the queries need.
type anonPlan struct {
	def   anonDef // range resolved: from (or null) and to
	loc   *time.Location
	qb    *queryBuilder
	where []string
	codes []string // SQL of the code of each field, in definition order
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
	for _, name := range def.Fields {
		p.codes = append(p.codes, anonCodeSQL(q.add(name)))
	}
	return p, nil
}

func ptr[T any](v T) *T { return &v }

// timeParam is a UTC time as a parameter, read by ClickHouse as a DateTime64.
func (q *queryBuilder) timeParam(t time.Time) string {
	return "toDateTime64(" + q.add(clockTime(t)) + ", 3, 'UTC')"
}

// anonCodeTemplate classifies one field of a record: 0 missing (absent, null or empty), 1 ok (only tags),
// 2 partial (a tag and other text), 3 failed (no tag; a value that is not a string is failed).
// JSONExtractString decodes escapes such as <, so the match sees the real text.
const anonCodeTemplate = `multiIf(
NOT JSONHas(raw, @F@) OR JSONType(raw, @F@) = 'Null' OR (JSONType(raw, @F@) = 'String' AND trimBoth(JSONExtractString(raw, @F@)) = ''), 0,
JSONType(raw, @F@) = 'String' AND match(JSONExtractString(raw, @F@), '^\\s*(@TAG@\\s*)+$'), 1,
JSONType(raw, @F@) = 'String' AND match(JSONExtractString(raw, @F@), '@TAG@'), 2,
3)`

// anonCodeSQL is the code of the field named by the parameter placeholder fp.
func anonCodeSQL(fp string) string {
	return strings.NewReplacer("@F@", fp, "@TAG@", tags.PlaceholderPattern).Replace(anonCodeTemplate)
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
// Columns: b (bucket start, Unix seconds), t (total), r0..r3 (record status codes), f<i>_<code>.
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
	}
	return "SELECT " + strings.Join(cols, ", ") + " FROM (" + p.inner(false, nil) +
		") GROUP BY " + start + " ORDER BY " + start + " FORMAT JSONEachRow"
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
