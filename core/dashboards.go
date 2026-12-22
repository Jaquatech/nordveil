package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Jaquatech/nordveil/internal/web"
	"github.com/jackc/pgx/v5"
)

// maxTiles is the most tiles a dashboard holds.
const maxTiles = 24

// refreshOptions are the refresh intervals a dashboard may use, in seconds. 0 is off.
var refreshOptions = []int{0, 5, 30, 60, 300}

var (
	tileWidths  = []string{"quarter", "third", "half", "two-thirds", "full"}
	tileAccents = []string{"", "blue", "green", "violet", "aurora"}
)

// dashboardDef is what a dashboard shows: how often its tiles reload, its saved date range and the tiles in order.
// Override applies the range to every report, not only the reports that follow the dashboard.
type dashboardDef struct {
	Group          string          `json:"group,omitempty"`
	Description    string          `json:"description,omitempty"`
	RefreshSeconds int             `json:"refreshSeconds"`
	Range          *dashboardRange `json:"range"`
	Override       bool            `json:"override"`
	Tiles          []tile          `json:"tiles"`
}

// dashboardRange is a saved date range of a dashboard: relative (last) or fixed (from and/or to, RFC 3339).
// It has no field: each report says which of its own datetime fields it filters on.
type dashboardRange struct {
	Last *lastDef `json:"last,omitempty"`
	From *string  `json:"from,omitempty"`
	To   *string  `json:"to,omitempty"`
}

// checkDashboardRange checks a saved range the way a report range is checked. A nil range is all time.
func checkDashboardRange(rg *dashboardRange) error {
	if rg == nil {
		return nil
	}
	fixed := rg.From != nil || rg.To != nil
	if fixed == (rg.Last != nil) {
		return badReport("range: give either last, or from and/or to")
	}
	if rg.Last != nil {
		_, err := lastStart(time.Now(), time.UTC, *rg.Last)
		return err
	}
	var from, to time.Time
	var err error
	if rg.From != nil {
		if from, err = time.Parse(time.RFC3339, *rg.From); err != nil {
			return badReport("range: from and to must be RFC 3339 times")
		}
	}
	if rg.To != nil {
		if to, err = time.Parse(time.RFC3339, *rg.To); err != nil {
			return badReport("range: from and to must be RFC 3339 times")
		}
	}
	if rg.From != nil && rg.To != nil && from.After(to) {
		return badReport("range: from is after to")
	}
	return nil
}

// tile is one item on a dashboard: a saved report (kind "" or "report") or a live incoming records feed ("feed").
// A report tile keeps the report's id even after the report is deleted.
type tile struct {
	Kind     string `json:"kind,omitempty"`
	ReportID int64  `json:"reportId,omitempty"`
	API      string `json:"api,omitempty"`
	Width    string `json:"width"`
	Accent   string `json:"accent,omitempty"`
}

func (t tile) isFeed() bool { return t.Kind == "feed" }

// savedDashboard is a dashboard kept under a name.
type savedDashboard struct {
	ID         int64           `json:"id"`
	Name       string          `json:"name"`
	Definition json.RawMessage `json:"definition"`
	UpdatedAt  time.Time       `json:"updatedAt"`
}

// dashboardBody is what a dashboard is created or changed with.
type dashboardBody struct {
	Name       string       `json:"name"`
	Definition dashboardDef `json:"definition"`
}

const dashboardColumns = `id, name, definition, updated_at`

func scanDashboard(row pgx.Row) (savedDashboard, error) {
	var d savedDashboard
	var definition []byte
	err := row.Scan(&d.ID, &d.Name, &definition, &d.UpdatedAt)
	d.Definition = definition
	return d, err
}

// checkDashboardDef checks the shape of a definition: group, description, refresh interval, tile count, widths and accents.
func checkDashboardDef(def dashboardDef) error {
	if utf8.RuneCountInString(def.Group) > 100 || strings.ContainsRune(def.Group, 0) {
		return badReport("group must be at most 100 characters")
	}
	if utf8.RuneCountInString(def.Description) > 200 || strings.ContainsRune(def.Description, 0) {
		return badReport("description must be at most 200 characters")
	}
	if !slices.Contains(refreshOptions, def.RefreshSeconds) {
		return badReport("refreshSeconds must be 0, 5, 30, 60 or 300")
	}
	if err := checkDashboardRange(def.Range); err != nil {
		return err
	}
	if len(def.Tiles) > maxTiles {
		return badReport("a dashboard holds at most %d tiles", maxTiles)
	}
	for i, t := range def.Tiles {
		if t.Kind != "" && t.Kind != "report" && t.Kind != "feed" {
			return badReport("tile %d kind must be report or feed", i+1)
		}
		if t.isFeed() {
			if t.ReportID != 0 {
				return badReport("tile %d: feed tile takes no reportId", i+1)
			}
			if t.API != "" && !slugPattern.MatchString(t.API) {
				return badReport("tile %d: invalid api slug", i+1)
			}
		} else if t.API != "" {
			return badReport("tile %d: report tile takes no api", i+1)
		}
		if !slices.Contains(tileWidths, t.Width) {
			return badReport("tile %d width must be quarter, third, half, two-thirds or full", i+1)
		}
		if !slices.Contains(tileAccents, t.Accent) {
			return badReport("tile %d accent must be blue, green, violet or aurora", i+1)
		}
	}
	return nil
}

// checkTileReports checks that every report tile names one of the existing reports. Feed tiles are skipped.
func checkTileReports(tiles []tile, existing []int64) error {
	for i, t := range tiles {
		if t.isFeed() {
			continue
		}
		if !slices.Contains(existing, t.ReportID) {
			return badReport("tile %d: report %d does not exist", i+1, t.ReportID)
		}
	}
	return nil
}

// checkDashboardBody decodes a dashboard and checks it. It writes the error reply itself and reports false
// when the body is refused.
func (s *Server) checkDashboardBody(w http.ResponseWriter, r *http.Request) (dashboardBody, []byte, bool) {
	var in dashboardBody
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<18)).Decode(&in); err != nil {
		web.Error(w, http.StatusBadRequest, "invalid JSON")
		return in, nil, false
	}
	name, err := cleanName(in.Name)
	if err != nil {
		reportFailure(w, "check dashboard", err)
		return in, nil, false
	}
	in.Name = name
	in.Definition.Group = strings.TrimSpace(in.Definition.Group)
	in.Definition.Description = strings.TrimSpace(in.Definition.Description)
	if in.Definition.Tiles == nil {
		in.Definition.Tiles = []tile{}
	}
	if err := checkDashboardDef(in.Definition); err != nil {
		reportFailure(w, "check dashboard", err)
		return in, nil, false
	}
	if err := s.checkReportsExist(r, in.Definition.Tiles); err != nil {
		reportFailure(w, "check dashboard", err)
		return in, nil, false
	}
	definition, err := json.Marshal(in.Definition)
	if err != nil {
		fail(w, "encode dashboard", err)
		return in, nil, false
	}
	return in, definition, true
}

// checkReportsExist looks up the reports that report tiles name, and any API slugs that feed tiles name.
func (s *Server) checkReportsExist(r *http.Request, tiles []tile) error {
	ids := make([]int64, 0, len(tiles))
	slugs := make([]string, 0)
	for _, t := range tiles {
		if t.isFeed() {
			if t.API != "" {
				slugs = append(slugs, t.API)
			}
			continue
		}
		ids = append(ids, t.ReportID)
	}
	var existing []int64
	if len(ids) > 0 {
		rows, err := s.db.Query(r.Context(), `SELECT id FROM reports WHERE id = ANY($1)`, ids)
		if err != nil {
			return err
		}
		existing, err = pgx.CollectRows(rows, pgx.RowTo[int64])
		if err != nil {
			return err
		}
	}
	if err := checkTileReports(tiles, existing); err != nil {
		return err
	}
	if len(slugs) > 0 {
		rows, err := s.db.Query(r.Context(), `SELECT slug FROM apis WHERE slug = ANY($1)`, slugs)
		if err != nil {
			return err
		}
		found, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return err
		}
		for i, t := range tiles {
			if t.isFeed() && t.API != "" && !slices.Contains(found, t.API) {
				return badReport("tile %d: api %q does not exist", i+1, t.API)
			}
		}
	}
	return nil
}

func (s *Server) listDashboards(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.Query(r.Context(), `SELECT `+dashboardColumns+` FROM dashboards ORDER BY name, id`)
	if err != nil {
		fail(w, "list dashboards", err)
		return
	}
	dashboards, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (savedDashboard, error) {
		return scanDashboard(row)
	})
	if err != nil {
		fail(w, "list dashboards", err)
		return
	}
	if dashboards == nil {
		dashboards = []savedDashboard{}
	}
	web.JSON(w, http.StatusOK, map[string]any{"dashboards": dashboards})
}

func (s *Server) getDashboard(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r.PathValue("id"))
	if !ok {
		web.Error(w, http.StatusNotFound, "no such dashboard")
		return
	}
	d, err := scanDashboard(s.db.QueryRow(r.Context(),
		`SELECT `+dashboardColumns+` FROM dashboards WHERE id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		web.Error(w, http.StatusNotFound, "no such dashboard")
		return
	}
	if err != nil {
		fail(w, "get dashboard", err)
		return
	}
	web.JSON(w, http.StatusOK, d)
}

func (s *Server) createDashboard(w http.ResponseWriter, r *http.Request) {
	in, definition, ok := s.checkDashboardBody(w, r)
	if !ok {
		return
	}
	d, err := scanDashboard(s.db.QueryRow(r.Context(),
		`INSERT INTO dashboards (name, definition) VALUES ($1, $2) RETURNING `+dashboardColumns,
		in.Name, string(definition)))
	if err != nil {
		fail(w, "create dashboard", err)
		return
	}
	web.JSON(w, http.StatusCreated, d)
}

func (s *Server) updateDashboard(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r.PathValue("id"))
	if !ok {
		web.Error(w, http.StatusNotFound, "no such dashboard")
		return
	}
	in, definition, ok := s.checkDashboardBody(w, r)
	if !ok {
		return
	}
	d, err := scanDashboard(s.db.QueryRow(r.Context(),
		`UPDATE dashboards SET name = $2, definition = $3, updated_at = now() WHERE id = $1
		RETURNING `+dashboardColumns, id, in.Name, string(definition)))
	if errors.Is(err, pgx.ErrNoRows) {
		web.Error(w, http.StatusNotFound, "no such dashboard")
		return
	}
	if err != nil {
		fail(w, "update dashboard", err)
		return
	}
	web.JSON(w, http.StatusOK, d)
}

// deleteDashboard removes the dashboard only. The reports it shows stay.
func (s *Server) deleteDashboard(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r.PathValue("id"))
	if !ok {
		web.Error(w, http.StatusNotFound, "no such dashboard")
		return
	}
	tag, err := s.db.Exec(r.Context(), `DELETE FROM dashboards WHERE id = $1`, id)
	if err != nil {
		fail(w, "delete dashboard", err)
		return
	}
	if tag.RowsAffected() == 0 {
		web.Error(w, http.StatusNotFound, "no such dashboard")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
