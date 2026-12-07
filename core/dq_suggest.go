package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Jaquatech/nordveil/internal/schema"
	"github.com/Jaquatech/nordveil/internal/tags"
	"github.com/Jaquatech/nordveil/internal/web"
)

// Suggested rules: a starting point built from the schema and from what is stored. The distinct values of a
// field are read only for REPORTABLE string fields and only when there are few of them; no other value is
// read back.

const (
	dqSuggestMinRecords  = 20 // records with a usable value, in the window, before values are suggested
	dqSuggestMaxValues   = 10 // distinct values at most
	dqSuggestWindowDays  = 30
	dqSuggestAllowedFrom = dqSuggestMaxValues + 1 // one more than the most, to see that there are too many
)

// dqValues are the usable values of one field in the window: how many records had one, and up to 11 distinct.
type dqValues struct {
	Records  int64
	Distinct []string
}

// suggestRules returns the rules for the declared fields (the first dqMaxRules of them). negative says which
// numeric fields have a negative stored value. Fields with no rule are left out.
func suggestRules(fields []schema.Field, negative map[string]bool, values map[string]dqValues) map[string]dqRule {
	rules := map[string]dqRule{}
	unique := 0
	for i, f := range fields {
		if i >= dqMaxRules {
			break
		}
		r := dqRule{Required: f.Required, Type: true}
		switch {
		case f.Type == "datetime":
			r.NotFuture = true
		case isNumeric(f.Type) && !negative[f.Name]:
			r.Min = ptr(0.0)
		}
		if (f.Type == "string" || f.Type == "integer") && f.Required && (f.Name == "id" || strings.HasSuffix(f.Name, "_id")) &&
			unique < dqMaxUnique {
			r.Unique = true
			unique++
		}
		if v, ok := values[f.Name]; ok && f.Type == "string" && f.Reportable &&
			v.Records >= dqSuggestMinRecords && len(v.Distinct) >= 1 && len(v.Distinct) <= dqSuggestMaxValues {
			r.Allowed = slices.Sorted(slices.Values(v.Distinct))
		}
		if r.set() {
			rules[f.Name] = r
		}
	}
	return rules
}

// suggestSQL returns the two queries that suggestions need, with their parameters: negatives (all stored
// records of the API: a count of negative values per numeric field, columns n<i>) and values (the last 30 days:
// per reportable string field a count c<j> of usable values and up to 11 distinct ones v<j>). A query is "" when
// no field needs it. numeric and strs are the field names in column order.
func suggestSQL(slug string, fields []schema.Field, now time.Time) (q *queryBuilder, negatives, values string, numeric, strs []string) {
	q = &queryBuilder{values: map[string]string{}}
	api := "api_slug = " + q.add(slug)
	var ncols, vcols []string
	for i, f := range fields {
		if i >= dqMaxRules {
			break
		}
		fp := q.add(f.Name)
		switch {
		case isNumeric(f.Type):
			ncols = append(ncols, "toString(countIf(JSONType(raw, "+fp+") IN ('Int64', 'UInt64', 'Double') AND JSONExtractFloat(raw, "+fp+") < 0)) AS n"+strconv.Itoa(len(numeric)))
			numeric = append(numeric, f.Name)
		case f.Type == "string" && f.Reportable:
			text := "JSONExtractString(raw, " + fp + ")"
			j := strconv.Itoa(len(strs))
			// Usable: a string that is not empty, is not (and holds no) tag, and is at most 100 characters.
			usable := "(JSONType(raw, " + fp + ") = 'String' AND trimBoth(" + text + ") != '' AND lengthUTF8(" + text + ") <= " +
				strconv.Itoa(dqMaxAllowedLen) + " AND NOT match(" + text + ", '" + tags.PlaceholderPattern + "'))"
			vcols = append(vcols, "toString(countIf("+usable+")) AS c"+j,
				"groupUniqArrayIf("+strconv.Itoa(dqSuggestAllowedFrom)+")("+text+", "+usable+") AS v"+j)
			strs = append(strs, f.Name)
		}
	}
	if len(ncols) > 0 {
		negatives = "SELECT " + strings.Join(ncols, ", ") + " FROM records WHERE " + api + " FORMAT JSONEachRow"
	}
	if len(vcols) > 0 {
		since := now.Add(-dqSuggestWindowDays * 24 * time.Hour)
		values = "SELECT " + strings.Join(vcols, ", ") + " FROM records WHERE " + api + " AND received_at >= " +
			q.timeParam(since) + " FORMAT JSONEachRow"
	}
	return q, negatives, values, numeric, strs
}

// suggest runs the suggestion queries for an API and builds the rules.
func (s *Server) suggest(ctx context.Context, slug string, now time.Time) (map[string]dqRule, error) {
	released, err := s.loadReleased(ctx, slug)
	if err != nil {
		return nil, err
	}
	if len(released) == 0 {
		return nil, badReport("the API has no release yet")
	}
	q, negSQL, valSQL, numeric, strs := suggestSQL(slug, released, now)
	negative := map[string]bool{}
	if negSQL != "" {
		rows, err := s.suggestRows(ctx, q, negSQL)
		if err != nil {
			return nil, err
		}
		for i, name := range numeric {
			n, err := parseCount(rows["n"+strconv.Itoa(i)])
			if err != nil {
				return nil, err
			}
			negative[name] = n > 0
		}
	}
	values := map[string]dqValues{}
	if valSQL != "" {
		rows, err := s.suggestRows(ctx, q, valSQL)
		if err != nil {
			return nil, err
		}
		for j, name := range strs {
			n, err := parseCount(rows["c"+strconv.Itoa(j)])
			if err != nil {
				return nil, err
			}
			v := dqValues{Records: n}
			if err := json.Unmarshal([]byte(rows["v"+strconv.Itoa(j)]), &v.Distinct); err != nil {
				return nil, err
			}
			values[name] = v
		}
	}
	return suggestRules(released, negative, values), nil
}

// suggestRows runs a one-row query and returns its columns as text (arrays as JSON text).
func (s *Server) suggestRows(ctx context.Context, q *queryBuilder, sql string) (map[string]string, error) {
	params := paramsFor(sql, q.values)
	params["max_execution_time"] = dqQueryTimeout
	out, err := s.ch.Do(ctx, sql, params, nil)
	if err != nil {
		return nil, err
	}
	lines, err := eachLine[map[string]json.RawMessage](out)
	if err != nil || len(lines) != 1 {
		return nil, errBadAnswer
	}
	row := map[string]string{}
	for k, v := range lines[0] {
		var text string
		if json.Unmarshal(v, &text) == nil {
			row[k] = text // a count, sent as text
		} else {
			row[k] = string(v) // an array
		}
	}
	return row, nil
}

var errBadAnswer = errors.New("unexpected answer")

// suggestDQRoute answers POST /api/dq/suggest {"api": slug}. It returns the distinct values of reportable fields
// only (see AGENTS.md).
func (s *Server) suggestDQRoute(w http.ResponseWriter, r *http.Request) {
	var in struct {
		API string `json:"api"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); err != nil {
		web.Error(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	rules, err := s.suggest(r.Context(), in.API, time.Now())
	if err != nil {
		reportFailure(w, "suggest rules", err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	web.JSON(w, http.StatusOK, map[string]any{"rules": rules})
}
