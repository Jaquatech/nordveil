package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/Jaquatech/nordveil/internal/web"
	"github.com/jackc/pgx/v5"
)

// Templates and saved results of the data quality check: the same shapes and rules as the anonymization check's
// (anon_store.go), in the tables dq_templates and dq_runs. They share the row types, the name check, the run
// store interface and deleteRow.

// dqMaxRuns is the most saved results kept.
const dqMaxRuns = anonMaxRuns

type dqTemplateBody struct {
	Name       string `json:"name"`
	Definition dqDef  `json:"definition"`
}

// dqTemplateDef loads the definition of a template. An unknown id is a 404.
func (s *Server) dqTemplateDef(ctx context.Context, id int64) (dqDef, error) {
	var saved []byte
	err := s.db.QueryRow(ctx, `SELECT definition FROM dq_templates WHERE id = $1`, id).Scan(&saved)
	if errors.Is(err, pgx.ErrNoRows) {
		return dqDef{}, &reportError{status: http.StatusNotFound, msg: "no such template"}
	}
	if err != nil {
		return dqDef{}, err
	}
	var def dqDef
	return def, json.Unmarshal(saved, &def)
}

// checkDQTemplateBody decodes a template and checks its name and its definition like a run.
func (s *Server) checkDQTemplateBody(w http.ResponseWriter, r *http.Request) (dqTemplateBody, []byte, bool) {
	var in dqTemplateBody
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<18)).Decode(&in); err != nil {
		web.Error(w, http.StatusBadRequest, "invalid JSON")
		return in, nil, false
	}
	name, err := cleanName(in.Name)
	if err != nil {
		reportFailure(w, "check template", err)
		return in, nil, false
	}
	in.Name = name
	p, err := s.planDQ(r.Context(), in.Definition, time.Now())
	if err != nil {
		reportFailure(w, "check template", err)
		return in, nil, false
	}
	// Stored as chosen: the range stays relative or fixed, with the normal bucket, time zone and rules.
	stored := in.Definition
	stored.Bucket, stored.TZ, stored.Rules = p.def.Bucket, p.def.TZ, p.def.Rules
	definition, err := json.Marshal(stored)
	if err != nil {
		fail(w, "encode template", err)
		return in, nil, false
	}
	return in, definition, true
}

func (s *Server) listDQTemplates(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.Query(r.Context(), `SELECT `+templateColumns+` FROM dq_templates ORDER BY name, id`)
	if err != nil {
		fail(w, "list templates", err)
		return
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (anonTemplate, error) { return scanTemplate(row) })
	if err != nil {
		fail(w, "list templates", err)
		return
	}
	if list == nil {
		list = []anonTemplate{}
	}
	web.JSON(w, http.StatusOK, map[string]any{"templates": list})
}

func (s *Server) createDQTemplate(w http.ResponseWriter, r *http.Request) {
	in, definition, ok := s.checkDQTemplateBody(w, r)
	if !ok {
		return
	}
	t, err := scanTemplate(s.db.QueryRow(r.Context(),
		`INSERT INTO dq_templates (name, api_slug, definition) VALUES ($1, $2, $3) RETURNING `+templateColumns,
		in.Name, in.Definition.API, string(definition)))
	if err != nil {
		fail(w, "create template", err)
		return
	}
	web.JSON(w, http.StatusCreated, t)
}

func (s *Server) updateDQTemplate(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r.PathValue("id"))
	if !ok {
		web.Error(w, http.StatusNotFound, "no such template")
		return
	}
	in, definition, ok := s.checkDQTemplateBody(w, r)
	if !ok {
		return
	}
	t, err := scanTemplate(s.db.QueryRow(r.Context(),
		`UPDATE dq_templates SET name = $2, api_slug = $3, definition = $4, updated_at = now() WHERE id = $1
		RETURNING `+templateColumns, id, in.Name, in.Definition.API, string(definition)))
	if errors.Is(err, pgx.ErrNoRows) {
		web.Error(w, http.StatusNotFound, "no such template")
		return
	}
	if err != nil {
		fail(w, "update template", err)
		return
	}
	web.JSON(w, http.StatusOK, t)
}

func (s *Server) deleteDQTemplate(w http.ResponseWriter, r *http.Request) {
	s.deleteRow(w, r, `DELETE FROM dq_templates WHERE id = $1`, "template")
}

// Saved results: the definition and its counts, never record values.

type pgDQRuns struct{ s *Server }

// InsertRun implements anonRunStore for the dq_runs table.
func (p pgDQRuns) InsertRun(ctx context.Context, row anonRunRow, max int) (int64, bool, error) {
	var id int64
	err := p.s.db.QueryRow(ctx, `INSERT INTO dq_runs (name, template_id, api_slug, definition, result)
		SELECT $1, $2, $3, $4, $5 WHERE (SELECT count(*) FROM dq_runs) < $6 RETURNING id`,
		row.Name, row.TemplateID, row.API, string(row.Definition), string(row.Result), max).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	return id, err == nil, err
}

// dqSavedRunBody is the body of POST /api/dq/runs.
type dqSavedRunBody struct {
	Name       string `json:"name"`
	TemplateID *int64 `json:"templateId"`
	Definition dqDef  `json:"definition"`
}

// saveDQRun checks a saved result, runs its definition again and stores the fresh counts. Counts sent by the
// client are never used: the body has none. Problems are *reportError (400, 409).
func saveDQRun(ctx context.Context, store anonRunStore, run func(context.Context, dqDef) (dqResult, error),
	in dqSavedRunBody) (int64, error) {
	name, err := cleanName(in.Name)
	if err != nil {
		return 0, err
	}
	if err := checkSavedDef(anonDef{Range: in.Definition.Range}); err != nil {
		return 0, err
	}
	if in.TemplateID != nil && *in.TemplateID < 1 {
		return 0, badReport("templateId is not valid")
	}
	res, err := run(ctx, in.Definition)
	if err != nil {
		return 0, err
	}
	definition, err := json.Marshal(res.Definition)
	if err != nil {
		return 0, err
	}
	result, err := json.Marshal(res)
	if err != nil {
		return 0, err
	}
	id, stored, err := store.InsertRun(ctx, anonRunRow{Name: name, TemplateID: in.TemplateID,
		API: res.Definition.API, Definition: definition, Result: result}, dqMaxRuns)
	if err != nil {
		return 0, err
	}
	if !stored {
		return 0, &reportError{status: http.StatusConflict, msg: "at most 500 saved results are kept: delete one first"}
	}
	return id, nil
}

func (s *Server) createDQRun(w http.ResponseWriter, r *http.Request) {
	var in dqSavedRunBody
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<18)).Decode(&in); err != nil {
		web.Error(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	run := func(ctx context.Context, def dqDef) (dqResult, error) { return s.runDQ(ctx, def, time.Now()) }
	id, err := saveDQRun(r.Context(), pgDQRuns{s}, run, in)
	if err != nil {
		reportFailure(w, "save result", err)
		return
	}
	web.JSON(w, http.StatusCreated, map[string]int64{"id": id})
}

// dqRunSummary is a saved result in the list: counts only, no series.
type dqRunSummary struct {
	ID         int64     `json:"id"`
	Name       string    `json:"name"`
	API        string    `json:"api"`
	TemplateID *int64    `json:"templateId"`
	CreatedAt  time.Time `json:"createdAt"`
	Total      int64     `json:"total"`
	Records    dqCounts  `json:"records"`
}

func (s *Server) listDQRuns(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.Query(r.Context(), `SELECT id, name, api_slug, template_id, created_at,
		(result->>'total')::bigint, result->'records' FROM dq_runs ORDER BY created_at DESC, id DESC`)
	if err != nil {
		fail(w, "list results", err)
		return
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (dqRunSummary, error) {
		var s dqRunSummary
		var records []byte
		if err := row.Scan(&s.ID, &s.Name, &s.API, &s.TemplateID, &s.CreatedAt, &s.Total, &records); err != nil {
			return s, err
		}
		return s, json.Unmarshal(records, &s.Records)
	})
	if err != nil {
		fail(w, "list results", err)
		return
	}
	if list == nil {
		list = []dqRunSummary{}
	}
	web.JSON(w, http.StatusOK, map[string]any{"results": list})
}

func (s *Server) getDQRun(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r.PathValue("id"))
	if !ok {
		web.Error(w, http.StatusNotFound, "no such result")
		return
	}
	var out struct {
		ID         int64           `json:"id"`
		Name       string          `json:"name"`
		API        string          `json:"api"`
		TemplateID *int64          `json:"templateId"`
		CreatedAt  time.Time       `json:"createdAt"`
		Definition json.RawMessage `json:"definition"`
		Result     json.RawMessage `json:"result"`
	}
	var definition, result []byte
	err := s.db.QueryRow(r.Context(), `SELECT id, name, api_slug, template_id, created_at, definition, result
		FROM dq_runs WHERE id = $1`, id).Scan(&out.ID, &out.Name, &out.API, &out.TemplateID, &out.CreatedAt,
		&definition, &result)
	if errors.Is(err, pgx.ErrNoRows) {
		web.Error(w, http.StatusNotFound, "no such result")
		return
	}
	if err != nil {
		fail(w, "read result", err)
		return
	}
	out.Definition, out.Result = definition, result
	web.JSON(w, http.StatusOK, out)
}

func (s *Server) deleteDQRun(w http.ResponseWriter, r *http.Request) {
	s.deleteRow(w, r, `DELETE FROM dq_runs WHERE id = $1`, "result")
}
