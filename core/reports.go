package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Jaquatech/nordveil/internal/schema"
	"github.com/Jaquatech/nordveil/internal/web"
	"github.com/jackc/pgx/v5"
)

// reportQueryTimeout bounds one report in ClickHouse, in seconds.
const reportQueryTimeout = "20"

// resultRow is one group of a grouped report.
type resultRow struct {
	Key   string  `json:"key"`
	Value *string `json:"value"`
	Count int64   `json:"count"`
}

// resultTotal is the aggregate over all included records.
type resultTotal struct {
	Value *string `json:"value"`
	Count int64   `json:"count"`
}

// sampleRecord is one of the latest matching records. Tagged values are left out.
type sampleRecord struct {
	ReceivedAt string            `json:"receivedAt"`
	Values     map[string]string `json:"values"`
}

// reportResult is the answer to a report query.
type reportResult struct {
	Rows           []resultRow    `json:"rows"`
	Total          resultTotal    `json:"total"`
	ExcludedTagged int64          `json:"excludedTagged"`
	Skipped        int64          `json:"skipped"`
	Truncated      bool           `json:"truncated"`
	Decimals       *int           `json:"decimals"`
	RanAt          string         `json:"ranAt"`
	Sample         []sampleRecord `json:"sample"`
}

// Lines of the JSONEachRow answers. Numbers come as text (toString in the SQL).
type totalLine struct {
	Excluded string  `json:"excluded"`
	Skipped  string  `json:"skipped"`
	Cnt      string  `json:"cnt"`
	Value    *string `json:"value"`
}

type rowLine struct {
	Key   string  `json:"key"`
	Value *string `json:"value"`
	Cnt   string  `json:"cnt"`
}

type sampleLine struct {
	MS     string   `json:"ms"`
	Raw    string   `json:"raw"`
	Tagged []string `json:"tagged_fields"`
}

// eachLine decodes JSONEachRow output, one value per line.
func eachLine[T any](out []byte) ([]T, error) {
	var lines []T
	dec := json.NewDecoder(bytes.NewReader(out))
	for dec.More() {
		var line T
		if err := dec.Decode(&line); err != nil {
			return nil, err
		}
		lines = append(lines, line)
	}
	return lines, nil
}

// notFound is the error for an API that does not exist.
var notFound = &reportError{status: http.StatusNotFound, msg: "no such API"}

// planReport loads the released fields of the definition's API and checks the definition against them.
func (s *Server) planReport(ctx context.Context, def reportDef) (*reportPlan, error) {
	if !slugPattern.MatchString(def.API) {
		return nil, notFound
	}
	var released []byte
	err := s.db.QueryRow(ctx, `SELECT released_fields FROM apis WHERE slug = $1`, def.API).Scan(&released)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, notFound
	}
	if err != nil {
		return nil, err
	}
	var fields []schema.Field
	if released != nil {
		if err := json.Unmarshal(released, &fields); err != nil {
			return nil, err
		}
	}
	return buildReport(def, fields)
}

// reportFailure answers a problem with a definition with its own status, and anything else with a 500.
func reportFailure(w http.ResponseWriter, what string, err error) {
	var re *reportError
	if errors.As(err, &re) {
		web.Error(w, re.status, re.msg)
		return
	}
	fail(w, what, err)
}

// value is the text of an aggregate: null when nothing was aggregated, and rounded for a decimal measure.
func (p *reportPlan) value(raw *string, cnt int64) (*string, error) {
	if raw == nil || (cnt == 0 && p.op != "count") {
		return nil, nil
	}
	v := *raw
	if p.decimals != nil {
		var err error
		if v, err = formatDecimal(v, *p.decimals); err != nil {
			return nil, err
		}
	}
	return &v, nil
}

// paramsFor returns the time limit and the parameters that sql names, so each query sends only what it reads.
func paramsFor(sql string, all map[string]string) map[string]string {
	out := map[string]string{"max_execution_time": reportQueryTimeout}
	for k, v := range all {
		if strings.Contains(sql, "{"+strings.TrimPrefix(k, "param_")+":") {
			out[k] = v
		}
	}
	return out
}

// execute runs the plan's three queries and assembles the answer.
func (s *Server) execute(ctx context.Context, p *reportPlan) (reportResult, error) {
	res := reportResult{Rows: []resultRow{}, Sample: []sampleRecord{}, Decimals: p.decimals,
		RanAt: time.Now().UTC().Format(time.RFC3339)}

	out, err := s.ch.Do(ctx, p.total, paramsFor(p.total, p.params), nil)
	if err != nil {
		return res, err
	}
	totals, err := eachLine[totalLine](out)
	if err != nil {
		return res, err
	}
	if len(totals) != 1 {
		return res, fmt.Errorf("total query returned %d lines", len(totals))
	}
	t := totals[0]
	if res.ExcludedTagged, err = strconv.ParseInt(t.Excluded, 10, 64); err != nil {
		return res, err
	}
	if res.Skipped, err = strconv.ParseInt(t.Skipped, 10, 64); err != nil {
		return res, err
	}
	if res.Total.Count, err = strconv.ParseInt(t.Cnt, 10, 64); err != nil {
		return res, err
	}
	if res.Total.Value, err = p.value(t.Value, res.Total.Count); err != nil {
		return res, err
	}

	if p.rows != "" {
		out, err := s.ch.Do(ctx, p.rows, paramsFor(p.rows, p.params), nil)
		if err != nil {
			return res, err
		}
		lines, err := eachLine[rowLine](out)
		if err != nil {
			return res, err
		}
		if len(lines) > maxRows {
			res.Truncated = true
			lines = lines[:maxRows]
		}
		for _, l := range lines {
			row := resultRow{Key: l.Key}
			if row.Count, err = strconv.ParseInt(l.Cnt, 10, 64); err != nil {
				return res, err
			}
			if row.Value, err = p.value(l.Value, row.Count); err != nil {
				return res, err
			}
			res.Rows = append(res.Rows, row)
		}
	}

	if p.sample == "" { // a plan without a sample query, for viewers
		return res, nil
	}
	out, err = s.ch.Do(ctx, p.sample, paramsFor(p.sample, p.params), nil)
	if err != nil {
		return res, err
	}
	samples, err := eachLine[sampleLine](out)
	if err != nil {
		return res, err
	}
	for _, l := range samples {
		ms, err := strconv.ParseInt(l.MS, 10, 64)
		if err != nil {
			return res, err
		}
		values, err := sampleValues(l.Raw, l.Tagged, p.sampleKeys)
		if err != nil {
			return res, err
		}
		res.Sample = append(res.Sample, sampleRecord{
			ReceivedAt: time.UnixMilli(ms).UTC().Format(time.RFC3339Nano),
			Values:     values,
		})
	}
	return res, nil
}

// sampleValues picks the usable fields of a stored record as text, leaving out tagged ones.
func sampleValues(raw string, tagged, keys []string) (map[string]string, error) {
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.UseNumber()
	var obj map[string]any
	if err := dec.Decode(&obj); err != nil {
		return nil, err
	}
	values := map[string]string{}
	for _, k := range keys {
		if slices.Contains(tagged, k) {
			continue
		}
		switch v := obj[k].(type) {
		case string:
			values[k] = v
		case json.Number:
			values[k] = v.String()
		case bool:
			values[k] = strconv.FormatBool(v)
		}
	}
	return values, nil
}

// runReport answers POST /api/reports/query.
func (s *Server) runReport(w http.ResponseWriter, r *http.Request) {
	var def reportDef
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<18)).Decode(&def); err != nil {
		web.Error(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	plan, err := s.planReport(r.Context(), def)
	if err != nil {
		reportFailure(w, "plan report", err)
		return
	}
	res, err := s.execute(r.Context(), plan)
	if err != nil {
		fail(w, "run report", err)
		return
	}
	web.JSON(w, http.StatusOK, res)
}

// runBody is what a saved report run may change: tz, range and bucket, which replace the saved ones. Other fields are ignored.
type runBody struct {
	TZ     *string         `json:"tz"`
	Range  json.RawMessage `json:"range"`  // absent keeps the saved range; null removes it
	Bucket *string         `json:"bucket"` // optional: replaces groupBy.bucket on a time-grouped report
}

// applyRun returns the saved definition with the run body's tz and range. An empty body changes nothing.
func applyRun(def reportDef, body io.Reader) (reportDef, error) {
	var in runBody
	if err := json.NewDecoder(body).Decode(&in); err != nil && !errors.Is(err, io.EOF) {
		return def, err
	}
	if in.TZ != nil {
		def.TZ = *in.TZ
	}
	if in.Range != nil {
		var rg *rangeDef
		if err := json.Unmarshal(in.Range, &rg); err != nil {
			return def, err
		}
		if rg != nil && rg.Follow {
			// Only the dashboard knows its range: the client sends the concrete one.
			return def, badReport("range: a run cannot follow; send the concrete range")
		}
		def.Range = rg
	}
	if in.Bucket != nil {
		if def.GroupBy == nil || def.GroupBy.Bucket == "" {
			return def, badReport("bucket: report is not grouped by time")
		}
		gb := *def.GroupBy
		gb.Bucket = *in.Bucket
		def.GroupBy = &gb
	}
	return def, nil
}

// runSaved answers POST /api/reports/{id}/run. It runs the saved definition; viewers get no sample records.
func (s *Server) runSaved(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r.PathValue("id"))
	if !ok {
		web.Error(w, http.StatusNotFound, "no such report")
		return
	}
	var saved []byte
	err := s.db.QueryRow(r.Context(), `SELECT definition FROM reports WHERE id = $1`, id).Scan(&saved)
	if errors.Is(err, pgx.ErrNoRows) {
		web.Error(w, http.StatusNotFound, "no such report")
		return
	}
	if err != nil {
		fail(w, "find report", err)
		return
	}
	var def reportDef
	if err := json.Unmarshal(saved, &def); err != nil {
		fail(w, "read saved report", err)
		return
	}
	def, err = applyRun(def, http.MaxBytesReader(w, r.Body, 1<<16))
	if err != nil {
		var re *reportError
		if errors.As(err, &re) {
			web.Error(w, re.status, re.msg)
			return
		}
		web.Error(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	plan, err := s.planReport(r.Context(), def)
	if err != nil {
		reportFailure(w, "plan report", err)
		return
	}
	if identityOf(r).Role == roleViewer {
		plan.sample = ""
	}
	res, err := s.execute(r.Context(), plan)
	if err != nil {
		fail(w, "run report", err)
		return
	}
	web.JSON(w, http.StatusOK, res)
}

// savedReport is a report definition kept under a name.
type savedReport struct {
	ID         int64           `json:"id"`
	Name       string          `json:"name"`
	Definition json.RawMessage `json:"definition"`
	UpdatedAt  time.Time       `json:"updatedAt"`
}

// reportBody is what a saved report is created or changed with.
type reportBody struct {
	Name       string    `json:"name"`
	Definition reportDef `json:"definition"`
}

const reportColumns = `id, name, definition, updated_at`

func scanReport(row pgx.Row) (savedReport, error) {
	var rep savedReport
	var definition []byte
	err := row.Scan(&rep.ID, &rep.Name, &definition, &rep.UpdatedAt)
	rep.Definition = definition
	return rep, err
}

// cleanName trims a name and checks its length. Reports and dashboards share the rule.
func cleanName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 100 || strings.ContainsRune(name, 0) {
		return "", badReport("name must be 1 to 100 characters")
	}
	return name, nil
}

// checkReportBody decodes a saved report and checks its name and its definition against the released API.
// It writes the error reply itself and reports false when the body is refused.
func (s *Server) checkReportBody(w http.ResponseWriter, r *http.Request) (reportBody, []byte, bool) {
	var in reportBody
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<18)).Decode(&in); err != nil {
		web.Error(w, http.StatusBadRequest, "invalid JSON")
		return in, nil, false
	}
	name, err := cleanName(in.Name)
	if err != nil {
		reportFailure(w, "check report", err)
		return in, nil, false
	}
	in.Name = name
	in.Definition.Group = strings.TrimSpace(in.Definition.Group)
	if _, err := s.planReport(r.Context(), in.Definition); err != nil {
		reportFailure(w, "check report", err)
		return in, nil, false
	}
	definition, err := json.Marshal(in.Definition)
	if err != nil {
		fail(w, "encode report", err)
		return in, nil, false
	}
	return in, definition, true
}

func (s *Server) listReports(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.Query(r.Context(), `SELECT `+reportColumns+` FROM reports ORDER BY name, id`)
	if err != nil {
		fail(w, "list reports", err)
		return
	}
	reports, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (savedReport, error) {
		return scanReport(row)
	})
	if err != nil {
		fail(w, "list reports", err)
		return
	}
	if reports == nil {
		reports = []savedReport{}
	}
	web.JSON(w, http.StatusOK, map[string]any{"reports": reports})
}

func (s *Server) createReport(w http.ResponseWriter, r *http.Request) {
	in, definition, ok := s.checkReportBody(w, r)
	if !ok {
		return
	}
	rep, err := scanReport(s.db.QueryRow(r.Context(),
		`INSERT INTO reports (name, api_slug, definition) VALUES ($1, $2, $3) RETURNING `+reportColumns,
		in.Name, in.Definition.API, string(definition)))
	if err != nil {
		fail(w, "create report", err)
		return
	}
	web.JSON(w, http.StatusCreated, rep)
}

func (s *Server) updateReport(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r.PathValue("id"))
	if !ok {
		web.Error(w, http.StatusNotFound, "no such report")
		return
	}
	in, definition, ok := s.checkReportBody(w, r)
	if !ok {
		return
	}
	rep, err := scanReport(s.db.QueryRow(r.Context(),
		`UPDATE reports SET name = $2, api_slug = $3, definition = $4, updated_at = now() WHERE id = $1
		RETURNING `+reportColumns, id, in.Name, in.Definition.API, string(definition)))
	if errors.Is(err, pgx.ErrNoRows) {
		web.Error(w, http.StatusNotFound, "no such report")
		return
	}
	if err != nil {
		fail(w, "update report", err)
		return
	}
	web.JSON(w, http.StatusOK, rep)
}

func (s *Server) deleteReport(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r.PathValue("id"))
	if !ok {
		web.Error(w, http.StatusNotFound, "no such report")
		return
	}
	tag, err := s.db.Exec(r.Context(), `DELETE FROM reports WHERE id = $1`, id)
	if err != nil {
		fail(w, "delete report", err)
		return
	}
	if tag.RowsAffected() == 0 {
		web.Error(w, http.StatusNotFound, "no such report")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
