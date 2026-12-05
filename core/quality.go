package main

import (
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Jaquatech/nordveil/internal/schema"
	"github.com/Jaquatech/nordveil/internal/web"
	"github.com/jackc/pgx/v5"
)

// Data quality: how complete and valid an API's data is, and whether personal data seems to have slipped
// through. The report counts values; it never returns, logs or samples one.

// maxQualityFields is the most field names a quality report lists. Declared fields come first.
const maxQualityFields = 200

// qualityTimeout limits each quality query in ClickHouse, in seconds.
const qualityTimeout = "30"

// qualityDays are the windows the quality route accepts, in days. 0 is all time.
var qualityDays = []int{1, 7, 30, 365, 0}

// qualityTimeLayout is how the window start is sent to ClickHouse: UTC, millisecond precision.
const qualityTimeLayout = "2006-01-02 15:04:05.000"

// The personal data patterns. They are fixed SQL literals; each backslash is doubled for ClickHouse's string syntax.
const (
	emailPattern      = `'[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\\.[A-Za-z]{2,}'`
	personalIDPattern = `'\\b[0-3][0-9][01][0-9]{3}[-+A-FU-Y][0-9]{3}[0-9A-Y]\\b'`
	phonePattern      = `'\\+[0-9]{1,3}[ -]?[0-9]{1,3}([ -]?[0-9]{2,4}){2,4}'`
	ibanPattern       = `'\\b[A-Z]{2}[0-9]{2}( ?[0-9A-Z]{4}){3,7}( ?[0-9A-Z]{1,3})?\\b'`
)

// qualityTotalsQuery counts the records of an API in the window, and those with a tagged field.
const qualityTotalsQuery = `SELECT count() AS records, countIf(notEmpty(tagged_fields)) AS anonymized
FROM records WHERE api_slug = {slug:String} AND received_at >= toDateTime64({since:String}, 3, 'UTC')
FORMAT JSONEachRow`

// qualityPIIQuery counts the values of the window that match a personal data pattern, over every key and
// without the field list limit: the privacy verdict depends on it. Tagged values are left out.
const qualityPIIQuery = `SELECT countIf(NOT has(tagged_fields, kv.1) AND (match(kv.2, ` + emailPattern + `)
OR match(kv.2, ` + personalIDPattern + `) OR match(kv.2, ` + phonePattern + `) OR match(kv.2, ` + ibanPattern + `))) AS hits
FROM records
ARRAY JOIN JSONExtractKeysAndValuesRaw(raw) AS kv
WHERE api_slug = {slug:String} AND received_at >= toDateTime64({since:String}, 3, 'UTC')
FORMAT JSONEachRow`

// scored is a value the type checks look at: present, not null and not anonymized.
const scored = `kv.2 != 'null' AND NOT has(tagged_fields, kv.1)`

// qualityFieldsQuery counts, per field name, the values of the window. The declared fields come first, then
// the rest by name; one row more than maxQualityFields tells the caller the list is cut.
const qualityFieldsQuery = `SELECT kv.1 AS name, count() AS present, countIf(kv.2 = 'null') AS nulls,
countIf(has(tagged_fields, kv.1)) AS anonymized,
countIf(` + scored + `) AS checked,
countIf(` + scored + ` AND toFloat64OrNull(kv.2) IS NULL) AS badNumber,
countIf(` + scored + ` AND toInt64OrNull(kv.2) IS NULL) AS badInteger,
countIf(` + scored + ` AND kv.2 NOT IN ('true', 'false')) AS badBoolean,
countIf(` + scored + ` AND NOT startsWith(kv.2, '"')) AS badString,
countIf(` + scored + ` AND (NOT startsWith(kv.2, '"') OR parseDateTime64BestEffortOrNull(trimBoth(kv.2, '"'), 3, 'UTC') IS NULL)) AS badDatetime,
countIf(NOT has(tagged_fields, kv.1) AND match(kv.2, ` + emailPattern + `)) AS piiEmail,
countIf(NOT has(tagged_fields, kv.1) AND match(kv.2, ` + personalIDPattern + `)) AS piiPersonalId,
countIf(NOT has(tagged_fields, kv.1) AND match(kv.2, ` + phonePattern + `)) AS piiPhone,
countIf(NOT has(tagged_fields, kv.1) AND match(kv.2, ` + ibanPattern + `)) AS piiIban
FROM records
ARRAY JOIN JSONExtractKeysAndValuesRaw(raw) AS kv
WHERE api_slug = {slug:String} AND received_at >= toDateTime64({since:String}, 3, 'UTC')
GROUP BY kv.1
ORDER BY has({declared:Array(String)}, kv.1) DESC, kv.1
LIMIT 201
FORMAT JSONEachRow`

// qualityTotals is the first row of qualityTotalsQuery.
type qualityTotals struct {
	Records    int64 `json:"records"`
	Anonymized int64 `json:"anonymized"`
}

// qualityPII is the first row of qualityPIIQuery: the values that match a personal data pattern.
type qualityPII struct {
	Hits int64 `json:"hits"`
}

// qualityRow is the counts of one field from qualityFieldsQuery.
type qualityRow struct {
	Name          string `json:"name"`
	Present       int64  `json:"present"`
	Nulls         int64  `json:"nulls"`
	Anonymized    int64  `json:"anonymized"`
	Checked       int64  `json:"checked"`
	BadNumber     int64  `json:"badNumber"`
	BadInteger    int64  `json:"badInteger"`
	BadBoolean    int64  `json:"badBoolean"`
	BadString     int64  `json:"badString"`
	BadDatetime   int64  `json:"badDatetime"`
	PIIEmail      int64  `json:"piiEmail"`
	PIIPersonalID int64  `json:"piiPersonalId"`
	PIIPhone      int64  `json:"piiPhone"`
	PIIIBAN       int64  `json:"piiIban"`
}

// invalid is the number of values of a declared field of type typ that do not match the type.
func (r qualityRow) invalid(typ string) int64 {
	switch typ {
	case "number", "decimal":
		return r.BadNumber
	case "integer":
		return r.BadInteger
	case "boolean":
		return r.BadBoolean
	case "string":
		return r.BadString
	case "datetime":
		return r.BadDatetime
	}
	return 0
}

// piiCounts are the values of one field that match a personal data pattern.
type piiCounts struct {
	Email      int64 `json:"email"`
	PersonalID int64 `json:"personalId"`
	Phone      int64 `json:"phone"`
	IBAN       int64 `json:"iban"`
}

// qualityField is one field of a quality report. Undeclared fields have declared false and no type or checks.
type qualityField struct {
	Name       string    `json:"name"`
	Declared   bool      `json:"declared"`
	Type       string    `json:"type"`
	Required   bool      `json:"required"`
	Present    int64     `json:"present"`
	Missing    int64     `json:"missing"`
	Nulls      int64     `json:"nulls"`
	Invalid    int64     `json:"invalid"`
	Anonymized int64     `json:"anonymized"`
	PII        piiCounts `json:"pii"`
}

// qualityReport is the answer of the quality route. Every number is a count or a percentage; no value is in it.
type qualityReport struct {
	Records           int64          `json:"records"`
	AnonymizedRecords int64          `json:"anonymizedRecords"`
	Fields            []qualityField `json:"fields"`
	Completeness      *float64       `json:"completeness"` // percent; null when there is nothing to measure
	Validity          *float64       `json:"validity"`     // percent; null when there is nothing to measure
	Privacy           string         `json:"privacy"`      // pass, fail or "no data"
	Truncated         bool           `json:"truncated"`
	RanAt             time.Time      `json:"ranAt"`
}

// percent is part of whole as a percentage rounded to one decimal, or nil when whole is zero.
func percent(part, whole int64) *float64 {
	if whole <= 0 {
		return nil
	}
	v := math.Round(float64(part)*1000/float64(whole)) / 10
	return &v
}

// buildQuality assembles the report from the counts. declared is the released schema; rows are the fields of
// qualityFieldsQuery, declared first. More rows than maxQualityFields means the list is cut. piiHits is the
// count of qualityPIIQuery, over every field: it alone decides the privacy verdict.
func buildQuality(declared []schema.Field, totals qualityTotals, rows []qualityRow, piiHits int64,
	ranAt time.Time) qualityReport {
	report := qualityReport{Records: totals.Records, AnonymizedRecords: totals.Anonymized, Privacy: "no data",
		RanAt: ranAt}
	byName := make(map[string]qualityRow, len(rows))
	for _, r := range rows {
		byName[r.Name] = r
	}
	fieldOf := func(name, typ string, required, isDeclared bool) (qualityField, qualityRow) {
		r := byName[name]
		f := qualityField{Name: name, Declared: isDeclared, Type: typ, Required: required,
			Present: r.Present, Nulls: r.Nulls, Anonymized: r.Anonymized,
			PII: piiCounts{Email: r.PIIEmail, PersonalID: r.PIIPersonalID, Phone: r.PIIPhone, IBAN: r.PIIIBAN}}
		if isDeclared {
			f.Missing = max(0, totals.Records-r.Present)
			f.Invalid = r.invalid(typ)
		}
		return f, r
	}

	var cells, nonNull, checked, valid int64
	var fields []qualityField
	names := map[string]bool{}
	for _, d := range declared {
		names[d.Name] = true
		f, r := fieldOf(d.Name, d.Type, d.Required, true)
		fields = append(fields, f)
		cells += totals.Records
		nonNull += max(0, r.Present-r.Nulls)
		checked += r.Checked
		valid += r.Checked - f.Invalid
	}
	for _, r := range rows {
		if !names[r.Name] {
			f, _ := fieldOf(r.Name, "", false, false)
			fields = append(fields, f)
		}
	}
	report.Truncated = len(rows) > maxQualityFields || len(fields) > maxQualityFields
	if len(fields) > maxQualityFields {
		fields = fields[:maxQualityFields]
	}
	report.Fields = fields
	report.Completeness = percent(nonNull, cells)
	report.Validity = percent(valid, checked)

	if totals.Records > 0 {
		report.Privacy = "pass"
		if piiHits > 0 {
			report.Privacy = "fail"
		}
	}
	return report
}

// parseDays reads the days parameter: one of qualityDays. Empty means 30.
func parseDays(text string) (int, bool) {
	if text == "" {
		return 30, true
	}
	n, err := strconv.Atoi(text)
	if err != nil {
		return 0, false
	}
	return n, slices.Contains(qualityDays, n)
}

// declaredArray is the ClickHouse array text of the declared field names. Names are checked by schema.Check,
// so they hold only letters, digits and underscores and need no escaping.
func declaredArray(fields []schema.Field) string {
	quoted := make([]string, len(fields))
	for i, f := range fields {
		quoted[i] = "'" + f.Name + "'"
	}
	return "[" + strings.Join(quoted, ",") + "]"
}

// quality answers GET /api/apis/{slug}/quality. It checks the released schema, which is what the records were
// received with. Admin only.
func (s *Server) quality(w http.ResponseWriter, r *http.Request) {
	days, ok := parseDays(r.URL.Query().Get("days"))
	if !ok {
		web.Error(w, http.StatusBadRequest, "days must be 1, 7, 30, 365 or 0 (all time)")
		return
	}
	slug := r.PathValue("slug")
	var released []byte
	err := s.db.QueryRow(r.Context(), `SELECT released_fields FROM apis WHERE slug = $1`, slug).Scan(&released)
	if errors.Is(err, pgx.ErrNoRows) {
		web.Error(w, http.StatusNotFound, "no such API")
		return
	}
	if err != nil {
		fail(w, "find api", err)
		return
	}
	if released == nil {
		web.Error(w, http.StatusBadRequest, "the API is a draft: release it first")
		return
	}
	var declared []schema.Field
	if err := json.Unmarshal(released, &declared); err != nil {
		fail(w, "read released fields", err)
		return
	}

	now := time.Now().UTC()
	since := time.Unix(0, 0).UTC()
	if days > 0 {
		since = now.AddDate(0, 0, -days)
	}
	params := map[string]string{
		"param_slug":         slug,
		"param_since":        since.Format(qualityTimeLayout),
		"max_execution_time": qualityTimeout,
		"output_format_json_quote_64bit_integers": "0",
	}
	out, err := s.ch.Do(r.Context(), qualityTotalsQuery, params, nil)
	if err != nil {
		fail(w, "count records", err)
		return
	}
	totalsRows, err := eachLine[qualityTotals](out)
	if err != nil {
		fail(w, "parse record counts", err)
		return
	}
	var totals qualityTotals
	if len(totalsRows) > 0 {
		totals = totalsRows[0]
	}

	out, err = s.ch.Do(r.Context(), qualityPIIQuery, params, nil)
	if err != nil {
		fail(w, "count personal data", err)
		return
	}
	piiRows, err := eachLine[qualityPII](out)
	if err != nil {
		fail(w, "parse personal data count", err)
		return
	}
	var pii qualityPII
	if len(piiRows) > 0 {
		pii = piiRows[0]
	}

	params["param_declared"] = declaredArray(declared)
	out, err = s.ch.Do(r.Context(), qualityFieldsQuery, params, nil)
	if err != nil {
		fail(w, "count fields", err)
		return
	}
	rows, err := eachLine[qualityRow](out)
	if err != nil {
		fail(w, "parse field counts", err)
		return
	}
	web.JSON(w, http.StatusOK, buildQuality(declared, totals, rows, pii.Hits, now))
}
