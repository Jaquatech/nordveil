package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Jaquatech/nordveil/internal/schema"
	"github.com/Jaquatech/nordveil/internal/web"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// apiInfo is an API as the admin API shows it.
type apiInfo struct {
	Slug              string         `json:"slug"`
	Name              string         `json:"name"`
	Fields            []schema.Field `json:"fields"`
	SchemaVersion     int            `json:"schemaVersion"`
	ReleasedFields    []schema.Field `json:"releasedFields"`    // null for a draft
	UnreleasedChanges bool           `json:"unreleasedChanges"` // released, and fields differ from releasedFields
}

// apiColumns are the columns that scanAPI reads, in order.
const apiColumns = `slug, name, fields, released_fields, schema_version,
	released_fields IS NOT NULL AND fields <> released_fields`

// deleteRecordsQuery removes the stored records of one API in ClickHouse.
const deleteRecordsQuery = `DELETE FROM records WHERE api_slug = {slug:String}`

func scanAPI(row pgx.Row) (apiInfo, error) {
	var a apiInfo
	var fields, released []byte
	if err := row.Scan(&a.Slug, &a.Name, &fields, &released, &a.SchemaVersion, &a.UnreleasedChanges); err != nil {
		return a, err
	}
	if err := json.Unmarshal(fields, &a.Fields); err != nil {
		return a, err
	}
	if released == nil {
		return a, nil
	}
	return a, json.Unmarshal(released, &a.ReleasedFields)
}

// checkDefinition reports the first problem with an API's name and fields. Create and update both use it.
func checkDefinition(name string, fields []schema.Field) error {
	if strings.TrimSpace(name) == "" {
		return errors.New("name is required")
	}
	return schema.Check(fields)
}

// validateUpdate checks an update of the API at slug. The body may repeat the slug but not change it.
func validateUpdate(slug string, in apiInfo) error {
	if in.Slug != "" && in.Slug != slug {
		return errors.New("slug cannot change")
	}
	return checkDefinition(in.Name, in.Fields)
}

// parseID accepts a positive decimal number only. It reads token and report ids.
func parseID(text string) (int64, bool) {
	id, err := strconv.ParseInt(text, 10, 64)
	return id, err == nil && id > 0
}

// deleteAPIRows deletes the records of an API, then its row. The row is deleted only if the records were,
// so a failed ClickHouse delete leaves the API as it was. found reports whether the row existed.
func deleteAPIRows(ctx context.Context, purge func(context.Context, string) error,
	remove func(context.Context, string) (bool, error), slug string) (bool, error) {
	if err := purge(ctx, slug); err != nil {
		return false, err
	}
	return remove(ctx, slug)
}

// insertAPIRows inserts a new API, then deletes records left under its slug, because the gateway may have
// accepted a few after an earlier delete. If that delete fails, the new row is removed again. An insert
// error is returned unchanged and nothing else runs.
func insertAPIRows(ctx context.Context, insert func(context.Context) error,
	purge func(context.Context, string) error, remove func(context.Context, string) (bool, error), slug string) error {
	if err := insert(ctx); err != nil {
		return err
	}
	if err := purge(ctx, slug); err != nil {
		if _, undoErr := remove(ctx, slug); undoErr != nil {
			log.Printf("remove new api after failed record purge: %v", undoErr)
		}
		return err
	}
	return nil
}

// purgeRecords deletes the stored records of one API.
func (s *Server) purgeRecords(ctx context.Context, slug string) error {
	_, err := s.ch.Do(ctx, deleteRecordsQuery, map[string]string{"param_slug": slug}, nil)
	return err
}

// removeAPI deletes an API row. Its client tokens go with it.
func (s *Server) removeAPI(ctx context.Context, slug string) (bool, error) {
	tag, err := s.db.Exec(ctx, `DELETE FROM apis WHERE slug = $1`, slug)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

func (s *Server) createAPI(w http.ResponseWriter, r *http.Request) {
	var in apiInfo
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&in); err != nil {
		web.Error(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if !slugPattern.MatchString(in.Slug) {
		web.Error(w, http.StatusBadRequest, "slug: 2-63 characters, a-z, 0-9 and -, starting with a letter")
		return
	}
	if err := checkDefinition(in.Name, in.Fields); err != nil {
		web.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	fields, err := json.Marshal(in.Fields)
	if err != nil {
		fail(w, "encode fields", err)
		return
	}
	err = insertAPIRows(r.Context(),
		func(ctx context.Context) error {
			_, err := s.db.Exec(ctx, `INSERT INTO apis (slug, name, fields) VALUES ($1, $2, $3)`,
				in.Slug, in.Name, string(fields))
			return err
		},
		s.purgeRecords, s.removeAPI, in.Slug)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		web.Error(w, http.StatusConflict, "an API with this slug exists")
		return
	}
	if err != nil {
		fail(w, "create api", err)
		return
	}
	web.JSON(w, http.StatusCreated, in)
}

// forReporting is what a reporter or viewer sees of an API: its released reportable fields, nothing of the draft.
func forReporting(a apiInfo) apiInfo {
	fields := []schema.Field{}
	for _, f := range a.ReleasedFields {
		if f.Reportable {
			fields = append(fields, f)
		}
	}
	return apiInfo{Slug: a.Slug, Name: a.Name, Fields: fields, SchemaVersion: a.SchemaVersion, ReleasedFields: fields}
}

// listAPIs shows every API to an administrator. Reporters and viewers see released APIs only, with released
// reportable fields only.
func (s *Server) listAPIs(w http.ResponseWriter, r *http.Request) {
	reporting := identityOf(r).Role != roleAdmin
	query := `SELECT ` + apiColumns + ` FROM apis ORDER BY slug`
	if reporting {
		query = `SELECT ` + apiColumns + ` FROM apis WHERE released_at IS NOT NULL ORDER BY slug`
	}
	rows, err := s.db.Query(r.Context(), query)
	if err != nil {
		fail(w, "list apis", err)
		return
	}
	apis, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (apiInfo, error) {
		return scanAPI(row)
	})
	if err != nil {
		fail(w, "list apis", err)
		return
	}
	if reporting {
		for i := range apis {
			apis[i] = forReporting(apis[i])
		}
	}
	web.JSON(w, http.StatusOK, map[string]any{"apis": apis})
}

// updateAPI changes the name and fields. The released schema stays as it is until the next release.
func (s *Server) updateAPI(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")
	var in apiInfo
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&in); err != nil {
		web.Error(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if err := validateUpdate(slug, in); err != nil {
		web.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	fields, err := json.Marshal(in.Fields)
	if err != nil {
		fail(w, "encode fields", err)
		return
	}
	api, err := scanAPI(s.db.QueryRow(r.Context(), `UPDATE apis SET name = $2, fields = $3 WHERE slug = $1
		RETURNING `+apiColumns, slug, in.Name, string(fields)))
	if errors.Is(err, pgx.ErrNoRows) {
		web.Error(w, http.StatusNotFound, "no such API")
		return
	}
	if err != nil {
		fail(w, "update api", err)
		return
	}
	web.JSON(w, http.StatusOK, api)
}

// deleteAPI removes the API's records from ClickHouse, then the API row with its tokens.
func (s *Server) deleteAPI(w http.ResponseWriter, r *http.Request) {
	found, err := deleteAPIRows(r.Context(), s.purgeRecords, s.removeAPI, r.PathValue("slug"))
	if err != nil {
		fail(w, "delete api", err)
		return
	}
	if !found {
		web.Error(w, http.StatusNotFound, "no such API")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// tokenInfo describes a client token. The token and its hash are never shown.
type tokenInfo struct {
	ID        int64     `json:"id"`
	Label     string    `json:"label"`
	CreatedAt time.Time `json:"createdAt"`
}

func (s *Server) listTokens(w http.ResponseWriter, r *http.Request) {
	var apiID int64
	err := s.db.QueryRow(r.Context(), `SELECT id FROM apis WHERE slug = $1`, r.PathValue("slug")).Scan(&apiID)
	if errors.Is(err, pgx.ErrNoRows) {
		web.Error(w, http.StatusNotFound, "no such API")
		return
	}
	if err != nil {
		fail(w, "find api", err)
		return
	}
	rows, err := s.db.Query(r.Context(), `SELECT id, label, created_at FROM api_tokens
		WHERE api_id = $1 ORDER BY created_at DESC, id DESC`, apiID)
	if err != nil {
		fail(w, "list tokens", err)
		return
	}
	tokens, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (tokenInfo, error) {
		var t tokenInfo
		err := row.Scan(&t.ID, &t.Label, &t.CreatedAt)
		return t, err
	})
	if err != nil {
		fail(w, "list tokens", err)
		return
	}
	web.JSON(w, http.StatusOK, map[string]any{"tokens": tokens})
}

// revokeToken deletes one client token of the API. A token of another API counts as unknown.
func (s *Server) revokeToken(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r.PathValue("id"))
	if !ok {
		web.Error(w, http.StatusNotFound, "no such token")
		return
	}
	tag, err := s.db.Exec(r.Context(), `DELETE FROM api_tokens t USING apis a
		WHERE t.api_id = a.id AND a.slug = $1 AND t.id = $2`, r.PathValue("slug"), id)
	if err != nil {
		fail(w, "revoke token", err)
		return
	}
	if tag.RowsAffected() == 0 {
		web.Error(w, http.StatusNotFound, "no such token")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
