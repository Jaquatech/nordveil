package main

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Jaquatech/nordveil/internal/clickhouse"
	"github.com/Jaquatech/nordveil/internal/release"
	"github.com/Jaquatech/nordveil/internal/schema"
	"github.com/Jaquatech/nordveil/internal/web"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var slugPattern = regexp.MustCompile(`^[a-z][a-z0-9-]{1,62}$`)

// Server is the management API. Admin routes accept the admin token or an administrator's session.
type Server struct {
	db                        *pgxpool.Pool
	ch                        *clickhouse.Client
	auth                      AuthStore
	adminToken, internalToken string
	cookieSecure              bool
	limiter                   loginLimiter
	uiDir                     string // built UI served at /; see ui.go
}

// Routes is the HTTP surface of core.
func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	admin := s.requireAdmin
	mux.HandleFunc("GET /healthz", s.health)
	mux.HandleFunc("POST /api/auth/login", s.login)
	mux.HandleFunc("POST /api/auth/logout", s.logout)
	mux.HandleFunc("GET /api/auth/me", s.me)
	mux.HandleFunc("GET /api/apis", admin(s.listAPIs))
	mux.HandleFunc("POST /api/apis", admin(s.createAPI))
	mux.HandleFunc("POST /api/apis/{slug}/release", admin(s.releaseAPI))
	mux.HandleFunc("POST /api/apis/{slug}/tokens", admin(s.createToken))
	mux.HandleFunc("GET /api/apis/{slug}/records", admin(s.listRecords))
	mux.HandleFunc("GET /internal/releases", web.RequireToken(s.internalToken, s.releases))
	mux.HandleFunc("/", s.serveUI)
	return mux
}

func fail(w http.ResponseWriter, what string, err error) {
	log.Printf("%s: %v", what, err)
	web.Error(w, http.StatusInternalServerError, "internal error")
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := s.db.Ping(ctx); err != nil {
		web.Error(w, http.StatusServiceUnavailable, "postgres unavailable")
		return
	}
	if _, err := s.ch.Do(ctx, "SELECT 1", nil, nil); err != nil {
		web.Error(w, http.StatusServiceUnavailable, "clickhouse unavailable")
		return
	}
	web.JSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

type apiInfo struct {
	Slug          string         `json:"slug"`
	Name          string         `json:"name"`
	Fields        []schema.Field `json:"fields"`
	SchemaVersion int            `json:"schemaVersion"`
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
	if strings.TrimSpace(in.Name) == "" {
		web.Error(w, http.StatusBadRequest, "name is required")
		return
	}
	if err := schema.Check(in.Fields); err != nil {
		web.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	fields, err := json.Marshal(in.Fields)
	if err != nil {
		fail(w, "encode fields", err)
		return
	}
	_, err = s.db.Exec(r.Context(), `INSERT INTO apis (slug, name, fields) VALUES ($1, $2, $3)`,
		in.Slug, in.Name, string(fields))
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		web.Error(w, http.StatusConflict, "an API with this slug exists")
		return
	}
	if err != nil {
		fail(w, "create api", err)
		return
	}
	in.SchemaVersion = 0
	web.JSON(w, http.StatusCreated, in)
}

func (s *Server) listAPIs(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.Query(r.Context(), `SELECT slug, name, fields, schema_version FROM apis ORDER BY slug`)
	if err != nil {
		fail(w, "list apis", err)
		return
	}
	apis, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (apiInfo, error) {
		var a apiInfo
		var fields []byte
		if err := row.Scan(&a.Slug, &a.Name, &fields, &a.SchemaVersion); err != nil {
			return a, err
		}
		return a, json.Unmarshal(fields, &a.Fields)
	})
	if err != nil {
		fail(w, "list apis", err)
		return
	}
	web.JSON(w, http.StatusOK, map[string]any{"apis": apis})
}

func (s *Server) releaseAPI(w http.ResponseWriter, r *http.Request) {
	var version int
	err := s.db.QueryRow(r.Context(), `UPDATE apis SET released_fields = fields, released_at = now(),
		schema_version = schema_version + 1 WHERE slug = $1 RETURNING schema_version`,
		r.PathValue("slug")).Scan(&version)
	if errors.Is(err, pgx.ErrNoRows) {
		web.Error(w, http.StatusNotFound, "no such API")
		return
	}
	if err != nil {
		fail(w, "release api", err)
		return
	}
	web.JSON(w, http.StatusOK, map[string]int{"schemaVersion": version})
}

// createToken returns the token once. Only its hash is stored.
func (s *Server) createToken(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Label string `json:"label"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); err != nil ||
		strings.TrimSpace(in.Label) == "" {
		web.Error(w, http.StatusBadRequest, "label is required")
		return
	}
	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		fail(w, "generate token", err)
		return
	}
	token := "nv_" + base64.RawURLEncoding.EncodeToString(secret)
	tag, err := s.db.Exec(r.Context(), `INSERT INTO api_tokens (api_id, label, token_hash)
		SELECT id, $2, $3 FROM apis WHERE slug = $1`, r.PathValue("slug"), in.Label, release.HashToken(token))
	if err != nil {
		fail(w, "create token", err)
		return
	}
	if tag.RowsAffected() == 0 {
		web.Error(w, http.StatusNotFound, "no such API")
		return
	}
	web.JSON(w, http.StatusCreated, map[string]string{"token": token})
}

func (s *Server) releases(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.Query(r.Context(), `SELECT a.slug, a.schema_version, a.released_fields,
		array_remove(array_agg(t.token_hash), NULL)
		FROM apis a LEFT JOIN api_tokens t ON t.api_id = a.id
		WHERE a.released_at IS NOT NULL GROUP BY a.id`)
	if err != nil {
		fail(w, "list releases", err)
		return
	}
	apis, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (release.API, error) {
		var a release.API
		var fields []byte
		if err := row.Scan(&a.Slug, &a.SchemaVersion, &fields, &a.TokenHashes); err != nil {
			return a, err
		}
		return a, json.Unmarshal(fields, &a.Fields)
	})
	if err != nil {
		fail(w, "list releases", err)
		return
	}
	web.JSON(w, http.StatusOK, map[string]any{"apis": apis})
}

const recordsQuery = `SELECT toString(record_id) AS id, received_at, schema_version, tagged_fields, raw
FROM records WHERE api_slug = {slug:String} ORDER BY received_at DESC LIMIT {limit:UInt32} FORMAT JSONEachRow`

type storedRecord struct {
	ID            string          `json:"id"`
	ReceivedAt    string          `json:"receivedAt"`
	SchemaVersion int             `json:"schemaVersion"`
	TaggedFields  []string        `json:"taggedFields"`
	Data          json.RawMessage `json:"data"`
}

func (s *Server) listRecords(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")
	if !slugPattern.MatchString(slug) {
		web.Error(w, http.StatusNotFound, "no such API")
		return
	}
	limit := 50
	if v, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil && v > 0 && v <= 500 {
		limit = v
	}
	out, err := s.ch.Do(r.Context(), recordsQuery,
		map[string]string{"param_slug": slug, "param_limit": strconv.Itoa(limit)}, nil)
	if err != nil {
		fail(w, "read records", err)
		return
	}
	records, err := parseRecords(out)
	if err != nil {
		fail(w, "parse records", err)
		return
	}
	web.JSON(w, http.StatusOK, map[string]any{"records": records})
}

func parseRecords(lines []byte) ([]storedRecord, error) {
	records := []storedRecord{}
	decoder := json.NewDecoder(strings.NewReader(string(lines)))
	for decoder.More() {
		var row struct {
			ID            string   `json:"id"`
			ReceivedAt    string   `json:"received_at"`
			SchemaVersion int      `json:"schema_version"`
			TaggedFields  []string `json:"tagged_fields"`
			Raw           string   `json:"raw"`
		}
		if err := decoder.Decode(&row); err != nil {
			return nil, err
		}
		records = append(records, storedRecord{row.ID, row.ReceivedAt, row.SchemaVersion, row.TaggedFields,
			json.RawMessage(row.Raw)})
	}
	return records, nil
}
