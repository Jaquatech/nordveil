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

// anonMaxRuns is the most saved results kept.
const anonMaxRuns = 500

// Templates: a check kept under a name, to run again on a new range or another API.

type anonTemplate struct {
	ID         int64           `json:"id"`
	Name       string          `json:"name"`
	API        string          `json:"api"`
	Definition json.RawMessage `json:"definition"`
	CreatedAt  time.Time       `json:"createdAt"`
	UpdatedAt  time.Time       `json:"updatedAt"`
}

type templateBody struct {
	Name       string  `json:"name"`
	Definition anonDef `json:"definition"`
}

const templateColumns = `id, name, api_slug, definition, created_at, updated_at`

func scanTemplate(row pgx.Row) (anonTemplate, error) {
	var t anonTemplate
	var definition []byte
	err := row.Scan(&t.ID, &t.Name, &t.API, &definition, &t.CreatedAt, &t.UpdatedAt)
	t.Definition = definition
	return t, err
}

// templateDef loads the definition of a template. An unknown id is a 404.
func (s *Server) templateDef(ctx context.Context, id int64) (anonDef, error) {
	var saved []byte
	err := s.db.QueryRow(ctx, `SELECT definition FROM anon_templates WHERE id = $1`, id).Scan(&saved)
	if errors.Is(err, pgx.ErrNoRows) {
		return anonDef{}, &reportError{status: http.StatusNotFound, msg: "no such template"}
	}
	if err != nil {
		return anonDef{}, err
	}
	var def anonDef
	return def, json.Unmarshal(saved, &def)
}

// checkTemplateBody decodes a template and checks its name and its definition like a run.
func (s *Server) checkTemplateBody(w http.ResponseWriter, r *http.Request) (templateBody, []byte, bool) {
	var in templateBody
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
	p, err := s.planAnon(r.Context(), in.Definition, time.Now())
	if err != nil {
		reportFailure(w, "check template", err)
		return in, nil, false
	}
	// Stored as chosen: the range stays relative or fixed, with the normal bucket and time zone.
	stored := in.Definition
	stored.Bucket, stored.TZ, stored.Expect = p.def.Bucket, p.def.TZ, p.def.Expect
	definition, err := json.Marshal(stored)
	if err != nil {
		fail(w, "encode template", err)
		return in, nil, false
	}
	return in, definition, true
}

func (s *Server) listTemplates(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.Query(r.Context(), `SELECT `+templateColumns+` FROM anon_templates ORDER BY name, id`)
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

func (s *Server) createTemplate(w http.ResponseWriter, r *http.Request) {
	in, definition, ok := s.checkTemplateBody(w, r)
	if !ok {
		return
	}
	t, err := scanTemplate(s.db.QueryRow(r.Context(),
		`INSERT INTO anon_templates (name, api_slug, definition) VALUES ($1, $2, $3) RETURNING `+templateColumns,
		in.Name, in.Definition.API, string(definition)))
	if err != nil {
		fail(w, "create template", err)
		return
	}
	web.JSON(w, http.StatusCreated, t)
}

func (s *Server) updateTemplate(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r.PathValue("id"))
	if !ok {
		web.Error(w, http.StatusNotFound, "no such template")
		return
	}
	in, definition, ok := s.checkTemplateBody(w, r)
	if !ok {
		return
	}
	t, err := scanTemplate(s.db.QueryRow(r.Context(),
		`UPDATE anon_templates SET name = $2, api_slug = $3, definition = $4, updated_at = now() WHERE id = $1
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

func (s *Server) deleteTemplate(w http.ResponseWriter, r *http.Request) {
	s.deleteRow(w, r, `DELETE FROM anon_templates WHERE id = $1`, "template")
}

// deleteRow deletes the row of the path's id with the statement, which takes the id as $1.
func (s *Server) deleteRow(w http.ResponseWriter, r *http.Request, statement, what string) {
	id, ok := parseID(r.PathValue("id"))
	if !ok {
		web.Error(w, http.StatusNotFound, "no such "+what)
		return
	}
	tag, err := s.db.Exec(r.Context(), statement, id)
	if err != nil {
		fail(w, "delete "+what, err)
		return
	}
	if tag.RowsAffected() == 0 {
		web.Error(w, http.StatusNotFound, "no such "+what)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// Saved results: the definition and its counts, never record values.

// anonRunRow is a saved result as stored.
type anonRunRow struct {
	Name       string
	TemplateID *int64
	API        string
	Definition []byte
	Result     []byte
}

// anonRunStore keeps saved results. InsertRun stores one only while fewer than max exist (checked in the
// same statement as the insert) and reports whether it did.
type anonRunStore interface {
	InsertRun(ctx context.Context, row anonRunRow, max int) (id int64, stored bool, err error)
}

type pgRuns struct{ s *Server }

func (p pgRuns) InsertRun(ctx context.Context, row anonRunRow, max int) (int64, bool, error) {
	var id int64
	err := p.s.db.QueryRow(ctx, `INSERT INTO anon_runs (name, template_id, api_slug, definition, result)
		SELECT $1, $2, $3, $4, $5 WHERE (SELECT count(*) FROM anon_runs) < $6 RETURNING id`,
		row.Name, row.TemplateID, row.API, string(row.Definition), string(row.Result), max).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	return id, err == nil, err
}

// savedRunBody is the body of POST /api/anon/runs.
type savedRunBody struct {
	Name       string  `json:"name"`
	TemplateID *int64  `json:"templateId"`
	Definition anonDef `json:"definition"`
}

// checkSavedDef refuses a definition without an absolute range that ends: only then does a rerun give the
// same counts.
func checkSavedDef(def anonDef) error {
	if def.Range == nil || def.Range.Last != nil || def.Range.To == nil {
		return badReport("range: a saved result needs an absolute range with a to time")
	}
	return nil
}

// saveAnonRun checks a saved result, runs its definition again and stores the fresh counts. Counts sent by the
// client are never used: the body has none. Problems are *reportError (400, 409).
func saveAnonRun(ctx context.Context, store anonRunStore, run func(context.Context, anonDef) (anonResult, error),
	in savedRunBody) (int64, error) {
	name, err := cleanName(in.Name)
	if err != nil {
		return 0, err
	}
	if err := checkSavedDef(in.Definition); err != nil {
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
		API: res.Definition.API, Definition: definition, Result: result}, anonMaxRuns)
	if err != nil {
		return 0, err
	}
	if !stored {
		return 0, &reportError{status: http.StatusConflict, msg: "at most 500 saved results are kept: delete one first"}
	}
	return id, nil
}

func (s *Server) createRun(w http.ResponseWriter, r *http.Request) {
	var in savedRunBody
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<18)).Decode(&in); err != nil {
		web.Error(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	run := func(ctx context.Context, def anonDef) (anonResult, error) { return s.runAnon(ctx, def, time.Now()) }
	id, err := saveAnonRun(r.Context(), pgRuns{s}, run, in)
	if err != nil {
		reportFailure(w, "save result", err)
		return
	}
	web.JSON(w, http.StatusCreated, map[string]int64{"id": id})
}

// runSummary is a saved result in the list: counts only, no series.
type runSummary struct {
	ID         int64        `json:"id"`
	Name       string       `json:"name"`
	API        string       `json:"api"`
	TemplateID *int64       `json:"templateId"`
	CreatedAt  time.Time    `json:"createdAt"`
	Total      int64        `json:"total"`
	Records    statusCounts `json:"records"`
}

func (s *Server) listRuns(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.Query(r.Context(), `SELECT id, name, api_slug, template_id, created_at,
		(result->>'total')::bigint, result->'records' FROM anon_runs ORDER BY created_at DESC, id DESC`)
	if err != nil {
		fail(w, "list results", err)
		return
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (runSummary, error) {
		var s runSummary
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
		list = []runSummary{}
	}
	web.JSON(w, http.StatusOK, map[string]any{"results": list})
}

func (s *Server) getRun(w http.ResponseWriter, r *http.Request) {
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
		FROM anon_runs WHERE id = $1`, id).Scan(&out.ID, &out.Name, &out.API, &out.TemplateID, &out.CreatedAt,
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

func (s *Server) deleteRun(w http.ResponseWriter, r *http.Request) {
	s.deleteRow(w, r, `DELETE FROM anon_runs WHERE id = $1`, "result")
}
