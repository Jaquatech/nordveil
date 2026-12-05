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
	"github.com/Jaquatech/nordveil/internal/web"
	"github.com/jackc/pgx/v5"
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
	mux.HandleFunc("PUT /api/apis/{slug}", admin(s.updateAPI))
	mux.HandleFunc("DELETE /api/apis/{slug}", admin(s.deleteAPI))
	mux.HandleFunc("POST /api/apis/{slug}/release", admin(s.releaseAPI))
	mux.HandleFunc("GET /api/apis/{slug}/tokens", admin(s.listTokens))
	mux.HandleFunc("POST /api/apis/{slug}/tokens", admin(s.createToken))
	mux.HandleFunc("DELETE /api/apis/{slug}/tokens/{id}", admin(s.revokeToken))
	mux.HandleFunc("GET /api/apis/{slug}/records", admin(s.listRecords))
	mux.HandleFunc("POST /api/reports/query", admin(s.runReport))
	mux.HandleFunc("GET /api/reports", admin(s.listReports))
	mux.HandleFunc("POST /api/reports", admin(s.createReport))
	mux.HandleFunc("PUT /api/reports/{id}", admin(s.updateReport))
	mux.HandleFunc("DELETE /api/reports/{id}", admin(s.deleteReport))
	mux.HandleFunc("GET /api/dashboards", admin(s.listDashboards))
	mux.HandleFunc("POST /api/dashboards", admin(s.createDashboard))
	mux.HandleFunc("GET /api/dashboards/{id}", admin(s.getDashboard))
	mux.HandleFunc("PUT /api/dashboards/{id}", admin(s.updateDashboard))
	mux.HandleFunc("DELETE /api/dashboards/{id}", admin(s.deleteDashboard))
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
