package main

import (
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Jaquatech/nordveil/internal/schema"
	_ "time/tzdata" // report time zones must work on Windows and in minimal images
)

// receivedField is the pseudo field for the time a record arrived. It is never tagged.
const receivedField = "$received"

// maxRows is the most rows a grouped report returns.
const maxRows = 500

// maxSample is the number of latest matching records a report returns.
const maxSample = 20

// maxFilters and maxInValues bound the size of a report definition.
const (
	maxFilters  = 10
	maxInValues = 50
)

var (
	decimalValue = regexp.MustCompile(`^-?[0-9]+(\.[0-9]+)?([eE][-+]?[0-9]+)?$`)
	integerValue = regexp.MustCompile(`^-?[0-9]+$`)
)

// reportDef is a report definition, as sent to the query route and stored with a saved report.
type reportDef struct {
	API     string      `json:"api"`
	Group   string      `json:"group,omitempty"`
	TZ      string      `json:"tz"`
	Measure measureDef  `json:"measure"`
	GroupBy *groupDef   `json:"groupBy"`
	Filters []filterDef `json:"filters"`
	Range   *rangeDef   `json:"range"`
	Chart   string      `json:"chart"`
}

type measureDef struct {
	Op    string `json:"op"`
	Field string `json:"field"`
}

type groupDef struct {
	Field  string `json:"field"`
	Bucket string `json:"bucket"`
}

type filterDef struct {
	Field  string   `json:"field"`
	Op     string   `json:"op"`
	Values []string `json:"values"`
}

// rangeDef is the date range of a report. Exactly one mode is set: fixed (from and/or to), last (a count of
// units back from the run) or follow (the dashboard's range; no range when the report runs on its own).
type rangeDef struct {
	Field  string   `json:"field"`
	From   *string  `json:"from"`
	To     *string  `json:"to"`
	Last   *lastDef `json:"last"`
	Follow bool     `json:"follow"`
}

// lastDef is "the last N units": N from 1 to maxLast, unit minute, hour, day, week or month.
type lastDef struct {
	N    int    `json:"n"`
	Unit string `json:"unit"`
}

// maxLast is the most units a "last" range may count.
const maxLast = 10000

// checkRangeMode refuses a range that has no mode or more than one.
func checkRangeMode(rg rangeDef) error {
	modes := 0
	if rg.From != nil || rg.To != nil {
		modes++
	}
	if rg.Last != nil {
		modes++
	}
	if rg.Follow {
		modes++
	}
	if modes != 1 {
		return badReport("range: give exactly one of from or to, last, or follow")
	}
	return nil
}

// lastStart is the start of a "last" range: n units before now, in loc. Day, week and month use calendar
// arithmetic in loc, so the wall time stays the same across a clock change. Go's AddDate normalises a day
// that does not exist in the target month (31 March minus one month is 3 March in a non-leap February).
func lastStart(now time.Time, loc *time.Location, l lastDef) (time.Time, error) {
	if l.N < 1 || l.N > maxLast {
		return time.Time{}, badReport("range: last takes 1 to %d units", maxLast)
	}
	var start time.Time
	switch l.Unit {
	case "minute":
		start = now.Add(-time.Duration(l.N) * time.Minute)
	case "hour":
		start = now.Add(-time.Duration(l.N) * time.Hour)
	case "day":
		start = now.In(loc).AddDate(0, 0, -l.N)
	case "week":
		start = now.In(loc).AddDate(0, 0, -7*l.N)
	case "month":
		start = now.In(loc).AddDate(0, -l.N, 0)
	default:
		return time.Time{}, badReport("range: last unit must be minute, hour, day, week or month")
	}
	if start.Year() < 2001 {
		return time.Time{}, badReport("range: last reaches before 2001")
	}
	return start, nil
}

// rangeBounds returns the ClickHouse clock text of the lower and upper bound of a checked range. A nil bound
// is open. A follow range has no bounds.
func rangeBounds(rg rangeDef, now time.Time, loc *time.Location) (lower, upper *string, err error) {
	if err := checkRangeMode(rg); err != nil {
		return nil, nil, err
	}
	switch {
	case rg.Follow:
		return nil, nil, nil
	case rg.Last != nil:
		start, err := lastStart(now, loc, *rg.Last)
		if err != nil {
			return nil, nil, err
		}
		s := clockTime(start)
		return &s, nil, nil
	}
	for _, bound := range []*string{rg.From, rg.To} {
		if bound != nil {
			if _, err := time.Parse(time.RFC3339, *bound); err != nil {
				return nil, nil, badReport("range: from and to must be RFC 3339 times")
			}
		}
	}
	if rg.From != nil {
		s := clockText(*rg.From)
		lower = &s
	}
	if rg.To != nil {
		s := clockText(*rg.To)
		upper = &s
	}
	return lower, upper, nil
}

// reportError is a problem with a definition. Its status is sent back with its message.
type reportError struct {
	status int
	msg    string
}

func (e *reportError) Error() string { return e.msg }

func badReport(format string, args ...any) error {
	return &reportError{status: 400, msg: fmt.Sprintf(format, args...)}
}

// reportField is a field a report may use.
type reportField struct {
	name     string
	typ      string
	decimals int
	pseudo   bool // $received: stored outside raw, never tagged
}

// reportPlan is a checked definition: the SQL to run, its parameters and what the response needs.
type reportPlan struct {
	op         string
	decimals   *int // decimal measure only
	timeGroup  bool
	sampleKeys []string // usable field names shown in the sample
	total      string
	rows       string // empty without groupBy
	sample     string
	params     map[string]string
}

// queryBuilder turns values and field names into {pN:String} placeholders. The SQL text never holds them.
type queryBuilder struct {
	n      int
	values map[string]string
}

func (q *queryBuilder) add(v string) string {
	name := "p" + strconv.Itoa(q.n)
	q.n++
	q.values["param_"+name] = v
	return "{" + name + ":String}"
}

// raw is the JSON text of a field, or "" when the record does not hold it.
func (q *queryBuilder) raw(f reportField) string {
	return "JSONExtractRaw(raw, " + q.add(f.name) + ")"
}

// text is the string value of a field.
func (q *queryBuilder) text(f reportField) string {
	return "JSONExtractString(raw, " + q.add(f.name) + ")"
}

// dateOf is the time of a datetime field, NULL when it is missing or not a time.
func (q *queryBuilder) dateOf(f reportField) string {
	if f.pseudo {
		return "received_at"
	}
	return "parseDateTime64BestEffortOrNull(" + q.text(f) + ", 3, 'UTC')"
}

// numeric is the value of a number, integer or decimal field, NULL when it is missing or not a number.
// A decimal is rounded here, per record, before any sum, min, max or avg.
func (q *queryBuilder) numeric(f reportField) string {
	switch f.typ {
	case "integer":
		return "toInt64OrNull(" + q.raw(f) + ")"
	case "decimal":
		return fmt.Sprintf("round(toDecimal128OrNull(%s, 12), %d)", q.raw(f), f.decimals)
	default:
		return "toFloat64OrNull(" + q.raw(f) + ")"
	}
}

// groupKey is the group text of a record. A missing value is "".
func (q *queryBuilder) groupKey(f reportField) string {
	switch f.typ {
	case "string":
		return q.text(f)
	case "boolean":
		return q.raw(f)
	case "decimal":
		return fmt.Sprintf("ifNull(toString(toFloat64(round(toDecimal128OrNull(%s, 12), %d))), '')", q.raw(f), f.decimals)
	default:
		return "ifNull(toString(" + q.numeric(f) + "), '')"
	}
}

// bucket is the start of a time bucket as text, in the report's time zone. The time is x.
func (q *queryBuilder) bucket(bucket, x, tz string) string {
	switch bucket {
	case "day":
		return "formatDateTime(" + x + ", '%Y-%m-%d', " + q.add(tz) + ")"
	case "week":
		return "toString(toDate(toStartOfWeek(" + x + ", 1, " + q.add(tz) + ")))"
	case "month":
		return "toString(toDate(toStartOfMonth(" + x + ", " + q.add(tz) + ")))"
	default:
		return "toString(toDate(toStartOfYear(" + x + ", " + q.add(tz) + ")))"
	}
}

// aggregate is the aggregate over the included rows. Every op takes the included rows only.
func aggregate(op string) string {
	if op == "count" {
		return "countIf(inc)"
	}
	return op + "If(m, inc)"
}

// Validation of one field and one filter.

var (
	measureOps = []string{"count", "sum", "avg", "min", "max"}
	buckets    = []string{"day", "week", "month", "year"}
	charts     = []string{"bar", "line", "donut", "table", "number"}
)

func isNumeric(typ string) bool {
	return typ == "number" || typ == "integer" || typ == "decimal"
}

// checkFilter reports whether the op and values of a filter fit the field type.
func checkFilter(f reportField, fd filterDef) error {
	var allowed bool
	switch fd.Op {
	case "eq", "ne", "in":
		allowed = f.typ != "datetime"
	case "gte", "lte":
		allowed = isNumeric(f.typ) || f.typ == "datetime"
	default:
		return badReport("filter on %q: op must be eq, ne, in, gte or lte", f.name)
	}
	if !allowed {
		return badReport("filter on %q: op %s does not apply to a %s field", f.name, fd.Op, f.typ)
	}
	if fd.Op == "in" {
		if len(fd.Values) < 1 || len(fd.Values) > maxInValues {
			return badReport("filter on %q: in takes 1 to %d values", f.name, maxInValues)
		}
	} else if len(fd.Values) != 1 {
		return badReport("filter on %q: %s takes exactly one value", f.name, fd.Op)
	}
	for _, v := range fd.Values {
		if !validValue(f.typ, v) {
			// The value itself is not named: values are never echoed back.
			return badReport("filter on %q: a value does not match the field type %s", f.name, f.typ)
		}
	}
	return nil
}

// validValue reports whether a filter value text is a value of the field type.
func validValue(typ, v string) bool {
	switch typ {
	case "boolean":
		return v == "true" || v == "false"
	case "number", "decimal":
		// The pattern keeps ClickHouse from reading hex, inf or nan; ParseFloat refuses a value out of float64 range.
		_, err := strconv.ParseFloat(v, 64)
		return decimalValue.MatchString(v) && err == nil
	case "integer":
		if !integerValue.MatchString(v) {
			return false
		}
		_, err := strconv.ParseInt(v, 10, 64)
		return err == nil
	case "datetime":
		_, err := time.Parse(time.RFC3339, v)
		return err == nil
	}
	return true
}

// filterSQL is the predicate of a checked filter. Values and field names go in as parameters.
func (q *queryBuilder) filterSQL(f reportField, fd filterDef) string {
	var lhs string
	var rhs func(string) string
	switch f.typ {
	case "boolean":
		lhs = "if(" + q.raw(f) + " IN ('true', 'false'), " + q.raw(f) + ", NULL)"
		rhs = q.add
	case "integer":
		lhs = q.numeric(f)
		rhs = func(v string) string { return "toInt64(" + q.add(v) + ")" }
	case "number", "decimal":
		lhs = q.numeric(f)
		rhs = func(v string) string { return "toFloat64(" + q.add(v) + ")" }
	case "datetime":
		lhs = q.dateOf(f)
		rhs = func(v string) string { return "toDateTime64(" + q.add(clockText(v)) + ", 3, 'UTC')" }
	default:
		lhs = "nullIf(" + q.text(f) + ", '')"
		rhs = q.add
	}
	if fd.Op == "in" {
		parts := make([]string, len(fd.Values))
		for i, v := range fd.Values {
			parts[i] = rhs(v)
		}
		return lhs + " IN (" + strings.Join(parts, ", ") + ")"
	}
	symbol := map[string]string{"eq": "=", "ne": "!=", "gte": ">=", "lte": "<="}[fd.Op]
	return "(" + lhs + " " + symbol + " " + rhs(fd.Values[0]) + ")"
}

// clockText writes a checked RFC 3339 time as UTC text that ClickHouse reads exactly.
func clockText(v string) string {
	t, err := time.Parse(time.RFC3339, v)
	if err != nil {
		return v
	}
	return clockTime(t)
}

// clockTime writes a time as UTC text that ClickHouse reads exactly.
func clockTime(t time.Time) string {
	return t.UTC().Format("2006-01-02 15:04:05.000")
}

// lookupField finds a field a report may use. Non-reportable and unknown fields are refused by name.
func lookupField(usable map[string]reportField, name string) (reportField, error) {
	f, ok := usable[name]
	if !ok {
		return reportField{}, badReport("field %q is not a reportable field of this API", name)
	}
	return f, nil
}

// buildReport checks a definition against the released fields of its API and returns the SQL that runs it.
// released is empty for an API that has never been released. Every error is a *reportError with status 400.
func buildReport(def reportDef, released []schema.Field) (*reportPlan, error) {
	return buildReportAt(def, released, time.Now())
}

// buildReportAt is buildReport with the time of the run given, so a "last" range can be tested.
func buildReportAt(def reportDef, released []schema.Field, now time.Time) (*reportPlan, error) {
	if utf8.RuneCountInString(def.Group) > 100 || strings.ContainsRune(def.Group, 0) {
		return nil, badReport("group must be at most 100 characters")
	}
	if len(released) == 0 {
		return nil, badReport("the API has no release yet")
	}
	usable := map[string]reportField{receivedField: {name: receivedField, typ: "datetime", pseudo: true}}
	var sampleKeys []string
	for _, f := range released {
		if !f.Reportable {
			continue
		}
		rf := reportField{name: f.Name, typ: f.Type}
		if f.Decimals != nil {
			rf.decimals = *f.Decimals
		} else {
			rf.decimals = 2 // the schema default; released fields are always checked and stored with it
		}
		usable[f.Name] = rf
		sampleKeys = append(sampleKeys, f.Name)
	}

	tz := def.TZ
	if tz == "" {
		tz = "UTC"
	}
	if tz == "Local" {
		return nil, badReport("tz: unknown time zone")
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return nil, badReport("tz: unknown time zone")
	}
	if !slices.Contains(charts, def.Chart) {
		return nil, badReport("chart must be bar, line, donut, table or number")
	}

	q := &queryBuilder{values: map[string]string{}}
	p := &reportPlan{op: def.Measure.Op, sampleKeys: sampleKeys, params: q.values}

	if !slices.Contains(measureOps, def.Measure.Op) {
		return nil, badReport("measure.op must be count, sum, avg, min or max")
	}
	var used []reportField
	var measure *reportField
	if def.Measure.Op == "count" {
		if def.Measure.Field != "" {
			return nil, badReport("measure: count takes no field")
		}
	} else {
		if def.Measure.Field == "" {
			return nil, badReport("measure: %s needs a field", def.Measure.Op)
		}
		f, err := lookupField(usable, def.Measure.Field)
		if err != nil {
			return nil, err
		}
		if !isNumeric(f.typ) {
			return nil, badReport("measure: field %q is not a number", f.name)
		}
		measure = &f
		used = append(used, f)
		if f.typ == "decimal" {
			d := f.decimals
			p.decimals = &d
		}
	}

	var group *reportField
	if def.GroupBy != nil {
		f, err := lookupField(usable, def.GroupBy.Field)
		if err != nil {
			return nil, err
		}
		if f.typ == "datetime" {
			if !slices.Contains(buckets, def.GroupBy.Bucket) {
				return nil, badReport("groupBy: %q is a time field, bucket must be day, week, month or year", f.name)
			}
			p.timeGroup = true
		} else if def.GroupBy.Bucket != "" {
			return nil, badReport("groupBy: bucket applies only to a datetime field")
		}
		group = &f
		used = append(used, f)
	}

	if len(def.Filters) > maxFilters {
		return nil, badReport("at most %d filters", maxFilters)
	}
	type checked struct {
		f  reportField
		fd filterDef
	}
	var filters []checked
	for _, fd := range def.Filters {
		f, err := lookupField(usable, fd.Field)
		if err != nil {
			return nil, err
		}
		if err := checkFilter(f, fd); err != nil {
			return nil, err
		}
		filters = append(filters, checked{f, fd})
		used = append(used, f)
	}

	// A follow range is checked like the others but adds no condition: the report runs over all time.
	var rng *reportField
	var lower, upper *string
	if def.Range != nil {
		f, err := lookupField(usable, def.Range.Field)
		if err != nil {
			return nil, err
		}
		if f.typ != "datetime" {
			return nil, badReport("range: field %q is not a datetime field", f.name)
		}
		if lower, upper, err = rangeBounds(*def.Range, now, loc); err != nil {
			return nil, err
		}
		if !def.Range.Follow {
			rng = &f
			used = append(used, f)
		}
	}

	// Where: the API, then the range, then the filters. Each is an expression over raw.
	where := []string{"api_slug = " + q.add(def.API)}
	if rng != nil {
		if lower != nil {
			where = append(where, q.dateOf(*rng)+" >= toDateTime64("+q.add(*lower)+", 3, 'UTC')")
		}
		if upper != nil {
			where = append(where, q.dateOf(*rng)+" < toDateTime64("+q.add(*upper)+", 3, 'UTC')")
		}
	}
	for _, c := range filters {
		where = append(where, q.filterSQL(c.f, c.fd))
	}

	// Included rows are the matching rows without a tagged field in use, and with a value for the measure
	// and the group date. A matching row that fails only the last two is skipped, and counted as such.
	var cols []string
	var ok []string
	if measure != nil {
		cols = append(cols, "("+q.numeric(*measure)+") AS m")
		ok = append(ok, "isNotNull(m)")
	}
	if group != nil {
		if group.typ == "datetime" {
			x := q.dateOf(*group)
			cols = append(cols, "("+x+") AS d")
			ok = append(ok, "isNotNull(d)")
		}
	}
	okText := "1"
	if len(ok) > 0 {
		okText = strings.Join(ok, " AND ")
	}
	var tags []string
	seen := map[string]bool{}
	for _, f := range used {
		if f.pseudo || seen[f.name] {
			continue
		}
		seen[f.name] = true
		tags = append(tags, "has(tagged_fields, "+q.add(f.name)+")")
	}
	tagText := "false"
	if len(tags) > 0 {
		tagText = "(" + strings.Join(tags, " OR ") + ")"
	}
	groupText := "''"
	if group != nil {
		if group.typ == "datetime" {
			groupText = "ifNull(" + q.bucket(def.GroupBy.Bucket, "d", tz) + ", '')"
		} else {
			groupText = q.groupKey(*group)
		}
	}
	cols = append(cols, "("+groupText+") AS grp", "("+tagText+") AS tg", "("+okText+") AS ok", "((NOT tg) AND ok) AS inc")
	inner := "SELECT " + strings.Join(cols, ", ") + " FROM records WHERE " + strings.Join(where, " AND ")

	agg := aggregate(def.Measure.Op)
	p.total = "SELECT toString(countIf(tg)) AS excluded, toString(countIf((NOT tg) AND (NOT ok))) AS skipped, " +
		"toString(countIf(inc)) AS cnt, toString(" + agg + ") AS value FROM (" + inner + ") FORMAT JSONEachRow"
	if group != nil {
		order := agg + " DESC, key ASC"
		if p.timeGroup {
			order = "key ASC"
		}
		p.rows = "SELECT grp AS key, toString(" + agg + ") AS value, toString(countIf(inc)) AS cnt FROM (" + inner +
			") GROUP BY key HAVING countIf(inc) > 0 ORDER BY " + order + " LIMIT " + strconv.Itoa(maxRows+1) +
			" FORMAT JSONEachRow"
	}
	p.sample = "SELECT toString(toUnixTimestamp64Milli(received_at)) AS ms, raw, tagged_fields FROM records WHERE " +
		strings.Join(where, " AND ") + " ORDER BY received_at DESC LIMIT " + strconv.Itoa(maxSample) + " FORMAT JSONEachRow"
	return p, nil
}

// formatDecimal writes an aggregate of rounded values with exactly n decimals. Halves round away from zero.
func formatDecimal(text string, n int) (string, error) {
	r, ok := new(big.Rat).SetString(text)
	if !ok {
		return "", errors.New("not a decimal number")
	}
	return r.FloatString(n), nil
}
