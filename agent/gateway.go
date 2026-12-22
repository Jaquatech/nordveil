package main

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"sync"

	"github.com/Jaquatech/nordveil/internal/release"
	"github.com/Jaquatech/nordveil/internal/schema"
	"github.com/Jaquatech/nordveil/internal/tags"
	"github.com/Jaquatech/nordveil/internal/version"
	"github.com/Jaquatech/nordveil/internal/web"
)

const (
	maxBodyBytes = 10 << 20
	maxBatch     = 10000
	maxProblems  = 20
)

type releaseList struct {
	APIs []release.API `json:"apis"`
}

// Store writes JSONEachRow lines.
type Store func(ctx context.Context, rows []byte) error

// Gateway serves the released APIs.
type Gateway struct {
	store Store
	mu    sync.RWMutex
	apis  map[string]release.API
}

// NewGateway returns a gateway with no APIs yet.
func NewGateway(store Store) *Gateway {
	return &Gateway{store: store, apis: map[string]release.API{}}
}

// Load replaces the released APIs.
func (g *Gateway) Load(apis []release.API) {
	next := make(map[string]release.API, len(apis))
	for _, a := range apis {
		next[a.Slug] = a
	}
	g.mu.Lock()
	g.apis = next
	g.mu.Unlock()
}

// count returns how many APIs are in the current release set.
func (g *Gateway) count() int {
	g.mu.RLock()
	defer g.mu.RUnlock()
	return len(g.apis)
}

// Routes is the public HTTP surface.
func (g *Gateway) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		web.JSON(w, http.StatusOK, map[string]any{"status": "ok", "apis": g.count()})
	})
	mux.HandleFunc("GET /version", version.Handler("nordveil-agent"))
	mux.HandleFunc("POST /v1/ingest/{slug}", g.ingest)
	return mux
}

func (g *Gateway) authorize(slug, token string) (release.API, bool) {
	g.mu.RLock()
	api, found := g.apis[slug]
	g.mu.RUnlock()
	if !found || token == "" {
		return release.API{}, false
	}
	hash := []byte(release.HashToken(token))
	for _, known := range api.TokenHashes {
		if subtle.ConstantTimeCompare(hash, []byte(known)) == 1 {
			return api, true
		}
	}
	return release.API{}, false
}

type row struct {
	Slug          string          `json:"api_slug"`
	SchemaVersion int             `json:"schema_version"`
	TaggedFields  []string        `json:"tagged_fields"`
	Raw           string          `json:"raw"`
	Data          json.RawMessage `json:"data"`
}

type problem struct {
	Index  int      `json:"index"`
	Errors []string `json:"errors"`
}

// ingest accepts one JSON object or an array of objects. A batch is stored whole or not at all.
func (g *Gateway) ingest(w http.ResponseWriter, r *http.Request) {
	token := web.Bearer(r)
	if token == "" {
		token = r.Header.Get("X-Api-Token")
	}
	// An unknown API and a wrong token look the same to the caller.
	api, ok := g.authorize(r.PathValue("slug"), token)
	if !ok {
		web.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			web.Error(w, http.StatusRequestEntityTooLarge, "body is larger than 10 MB")
			return
		}
		web.Error(w, http.StatusBadRequest, "could not read the body")
		return
	}
	records, err := split(body)
	if err != nil {
		web.Error(w, http.StatusBadRequest, err.Error())
		return
	}

	var rows bytes.Buffer
	encoder := json.NewEncoder(&rows)
	var problems []problem
	for i, raw := range records {
		record, err := decodeObject(raw)
		if err != nil {
			problems = append(problems, problem{i, []string{err.Error()}})
		} else if found := schema.Validate(api.Fields, record, tags.Contains); len(found) > 0 {
			problems = append(problems, problem{i, found})
		}
		if len(problems) >= maxProblems {
			break
		}
		if len(problems) > 0 {
			continue
		}
		var compact bytes.Buffer
		data, err := json.Marshal(record) // drops duplicate keys
		if err == nil {
			err = json.Compact(&compact, raw)
		}
		if err == nil {
			err = encoder.Encode(row{api.Slug, api.SchemaVersion, tags.Fields(record), compact.String(), data})
		}
		if err != nil {
			web.Error(w, http.StatusBadRequest, "record could not be encoded")
			return
		}
	}
	if len(problems) > 0 {
		web.JSON(w, http.StatusBadRequest, map[string]any{"error": "validation failed", "records": problems})
		return
	}

	if err := g.store(r.Context(), rows.Bytes()); err != nil {
		log.Printf("store failed for %s: %v", api.Slug, err)
		web.Error(w, http.StatusServiceUnavailable, "could not store the records, try again")
		return
	}
	web.JSON(w, http.StatusAccepted, map[string]int{"accepted": len(records)})
}

func split(body []byte) ([]json.RawMessage, error) {
	trimmed := bytes.TrimSpace(body)
	if !json.Valid(trimmed) {
		return nil, errors.New("body is not valid JSON")
	}
	if trimmed[0] != '[' {
		return []json.RawMessage{trimmed}, nil
	}
	var records []json.RawMessage
	if err := json.Unmarshal(trimmed, &records); err != nil {
		return nil, errors.New("body is not valid JSON")
	}
	if len(records) == 0 || len(records) > maxBatch {
		return nil, errors.New("a batch holds 1 to 10000 records")
	}
	return records, nil
}

func decodeObject(raw json.RawMessage) (map[string]any, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var record map[string]any
	if err := decoder.Decode(&record); err != nil || record == nil {
		return nil, errors.New("record must be a JSON object")
	}
	return record, nil
}
