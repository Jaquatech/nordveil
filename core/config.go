package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/Jaquatech/nordveil/internal/schema"
	"github.com/Jaquatech/nordveil/internal/web"
	"github.com/jackc/pgx/v5"
)

// Configuration export and import (admin only): the definitions that move to another environment. A package
// never holds users, sessions, client tokens, saved results or records. Import only adds what is missing.

const (
	configFormat   = "nordveil-config"
	configVersion  = 1
	maxConfigBytes = 5 << 20
)

type configPackage struct {
	Format        string            `json:"format"`
	Version       int               `json:"version"`
	ExportedAt    string            `json:"exportedAt"`
	APIs          []configAPI       `json:"apis"`
	Reports       []configReport    `json:"reports"`
	Dashboards    []configDashboard `json:"dashboards"`
	AnonTemplates []configTemplate  `json:"anonTemplates"`
	DQTemplates   []configTemplate  `json:"dqTemplates"`
}

type configAPI struct {
	Slug     string         `json:"slug"`
	Name     string         `json:"name"`
	Fields   []schema.Field `json:"fields"`
	Released []schema.Field `json:"releasedFields"` // null for a draft
}

// configReport keeps its id of the source environment so that dashboard tiles can name it.
type configReport struct {
	ID         int64           `json:"id"`
	Name       string          `json:"name"`
	API        string          `json:"api"`
	Definition json.RawMessage `json:"definition"`
}

type configDashboard struct {
	Name       string       `json:"name"`
	Definition dashboardDef `json:"definition"`
}

type configTemplate struct {
	Name       string          `json:"name"`
	API        string          `json:"api"`
	Definition json.RawMessage `json:"definition"`
}

// named identifies a report or template: names are compared per API.
type named struct{ api, name string }

// configState is what the environment already has.
type configState struct {
	apis       map[string][]schema.Field // slug to released fields (nil for a draft)
	reports    map[named]int64
	dashboards map[string]bool
	anon, dq   map[named]bool
}

// configItem says what an import does with one entry of the package: add, skip (exists) or invalid.
type configItem struct {
	Type   string `json:"type"`
	Name   string `json:"name"`
	API    string `json:"api,omitempty"`
	Action string `json:"action"`
	Note   string `json:"note,omitempty"`
}

// configPlan is the checked import: the entries to insert and what happens to every entry.
type configPlan struct {
	items      []configItem
	apis       []configAPI
	reports    []configReport
	reportIDs  map[int64]int64 // source id to the id here, for reports that exist already
	dashboards []configDashboard
	anon, dq   []configTemplate
}

func (p *configPlan) note(kind, name, api, action, note string) {
	p.items = append(p.items, configItem{Type: kind, Name: name, API: api, Action: action, Note: note})
}

// planImport checks a package against the environment. It changes nothing.
func planImport(pkg configPackage, have configState, now time.Time) (*configPlan, error) {
	if pkg.Format != configFormat || pkg.Version != configVersion {
		return nil, badReport("this is not a Nordveil configuration file of version %d", configVersion)
	}
	p := &configPlan{items: []configItem{}, reportIDs: map[int64]int64{}}
	released := map[string][]schema.Field{}
	for slug, fields := range have.apis {
		released[slug] = fields
	}
	for _, a := range pkg.APIs {
		if _, ok := released[a.Slug]; ok {
			p.note("API", a.Name, a.Slug, "skip", "exists already")
			continue
		}
		if !slugPattern.MatchString(a.Slug) {
			p.note("API", a.Name, a.Slug, "invalid", "bad slug")
			continue
		}
		err := checkDefinition(a.Name, a.Fields)
		if err == nil && a.Released != nil {
			err = schema.Check(a.Released)
		}
		if err != nil {
			p.note("API", a.Name, a.Slug, "invalid", err.Error())
			continue
		}
		released[a.Slug] = a.Released
		p.apis = append(p.apis, a)
		note := "create client tokens after the import"
		if a.Released == nil {
			note = "draft, not released"
		}
		p.note("API", a.Name, a.Slug, "add", note)
	}

	available := map[int64]bool{} // source report ids that dashboards can use
	for _, r := range pkg.Reports {
		if id, ok := have.reports[named{r.API, r.Name}]; ok {
			p.reportIDs[r.ID] = id
			available[r.ID] = true
			p.note("Report", r.Name, r.API, "skip", "exists already")
			continue
		}
		var def reportDef
		_, err := cleanName(r.Name)
		if err == nil {
			err = json.Unmarshal(r.Definition, &def)
		}
		if err == nil {
			def.Group = strings.TrimSpace(def.Group)
		}
		if err == nil && def.API != r.API {
			err = badReport("the definition names another API")
		}
		if err == nil {
			_, err = buildReportAt(def, released[r.API], now)
		}
		if err != nil {
			p.note("Report", r.Name, r.API, "invalid", err.Error())
			continue
		}
		if r.Definition, err = json.Marshal(def); err != nil {
			return nil, err
		}
		available[r.ID] = true
		p.reports = append(p.reports, r)
		p.note("Report", r.Name, r.API, "add", "")
	}

	for _, d := range pkg.Dashboards {
		if have.dashboards[d.Name] {
			p.note("Dashboard", d.Name, "", "skip", "exists already")
			continue
		}
		_, err := cleanName(d.Name)
		d.Definition.Group = strings.TrimSpace(d.Definition.Group)
		if err == nil {
			err = checkDashboardDef(d.Definition)
		}
		if err != nil {
			p.note("Dashboard", d.Name, "", "invalid", err.Error())
			continue
		}
		before := len(d.Definition.Tiles)
		d.Definition.Tiles = slices.DeleteFunc(slices.Clone(d.Definition.Tiles),
			func(t tile) bool {
				if t.isFeed() {
					if t.API == "" {
						return false
					}
					_, ok := released[t.API]
					return !ok
				}
				return !available[t.ReportID]
			})
		note := ""
		if left := before - len(d.Definition.Tiles); left > 0 {
			note = fmt.Sprintf("%d tile(s) left out: report or API not imported", left)
		}
		p.dashboards = append(p.dashboards, d)
		p.note("Dashboard", d.Name, "", "add", note)
	}

	templates := func(kind string, list []configTemplate, exists map[named]bool,
		check func(configTemplate) (json.RawMessage, error)) (add []configTemplate) {
		for _, t := range list {
			if exists[named{t.API, t.Name}] {
				p.note(kind, t.Name, t.API, "skip", "exists already")
				continue
			}
			_, err := cleanName(t.Name)
			if err == nil {
				t.Definition, err = check(t)
			}
			if err != nil {
				p.note(kind, t.Name, t.API, "invalid", err.Error())
				continue
			}
			add = append(add, t)
			p.note(kind, t.Name, t.API, "add", "")
		}
		return add
	}
	p.anon = templates("Anonymization template", pkg.AnonTemplates, have.anon,
		func(t configTemplate) (json.RawMessage, error) {
			var def anonDef
			if err := json.Unmarshal(t.Definition, &def); err != nil {
				return nil, err
			}
			if def.API != t.API {
				return nil, badReport("the definition names another API")
			}
			if _, err := buildAnon(def, released[t.API], now); err != nil {
				return nil, err
			}
			return json.Marshal(def)
		})
	p.dq = templates("Data quality template", pkg.DQTemplates, have.dq,
		func(t configTemplate) (json.RawMessage, error) {
			var def dqDef
			if err := json.Unmarshal(t.Definition, &def); err != nil {
				return nil, err
			}
			if def.API != t.API {
				return nil, badReport("the definition names another API")
			}
			if _, err := buildDQ(def, released[t.API], now); err != nil {
				return nil, err
			}
			return json.Marshal(def)
		})
	return p, nil
}

// configRows is the part of pgx that reading the configuration needs.
type configRows interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

func queryAll[T any](ctx context.Context, db configRows, sql string, scan func(pgx.CollectableRow) (T, error)) ([]T, error) {
	rows, err := db.Query(ctx, sql)
	if err != nil {
		return nil, err
	}
	list, err := pgx.CollectRows(rows, scan)
	if list == nil {
		list = []T{}
	}
	return list, err
}

func scanConfigTemplate(row pgx.CollectableRow) (configTemplate, error) {
	var t configTemplate
	var definition []byte
	err := row.Scan(&t.Name, &t.API, &definition)
	t.Definition = definition
	return t, err
}

// readConfig reads every definition of the environment as a package.
func readConfig(ctx context.Context, db configRows) (configPackage, error) {
	pkg := configPackage{Format: configFormat, Version: configVersion}
	var err error
	pkg.APIs, err = queryAll(ctx, db, `SELECT slug, name, fields, released_fields FROM apis ORDER BY slug`,
		func(row pgx.CollectableRow) (configAPI, error) {
			var a configAPI
			var fields, released []byte
			if err := row.Scan(&a.Slug, &a.Name, &fields, &released); err != nil {
				return a, err
			}
			if err := json.Unmarshal(fields, &a.Fields); err != nil {
				return a, err
			}
			if released == nil {
				return a, nil
			}
			return a, json.Unmarshal(released, &a.Released)
		})
	if err != nil {
		return pkg, err
	}
	pkg.Reports, err = queryAll(ctx, db, `SELECT id, name, api_slug, definition FROM reports ORDER BY id`,
		func(row pgx.CollectableRow) (configReport, error) {
			var r configReport
			var definition []byte
			err := row.Scan(&r.ID, &r.Name, &r.API, &definition)
			r.Definition = definition
			return r, err
		})
	if err != nil {
		return pkg, err
	}
	pkg.Dashboards, err = queryAll(ctx, db, `SELECT name, definition FROM dashboards ORDER BY id`,
		func(row pgx.CollectableRow) (configDashboard, error) {
			var d configDashboard
			var definition []byte
			if err := row.Scan(&d.Name, &definition); err != nil {
				return d, err
			}
			return d, json.Unmarshal(definition, &d.Definition)
		})
	if err != nil {
		return pkg, err
	}
	pkg.AnonTemplates, err = queryAll(ctx, db,
		`SELECT name, api_slug, definition FROM anon_templates ORDER BY id`, scanConfigTemplate)
	if err != nil {
		return pkg, err
	}
	pkg.DQTemplates, err = queryAll(ctx, db,
		`SELECT name, api_slug, definition FROM dq_templates ORDER BY id`, scanConfigTemplate)
	return pkg, err
}

func stateOf(pkg configPackage) configState {
	have := configState{apis: map[string][]schema.Field{}, reports: map[named]int64{},
		dashboards: map[string]bool{}, anon: map[named]bool{}, dq: map[named]bool{}}
	for _, a := range pkg.APIs {
		have.apis[a.Slug] = a.Released
	}
	for _, r := range pkg.Reports {
		have.reports[named{r.API, r.Name}] = r.ID
	}
	for _, d := range pkg.Dashboards {
		have.dashboards[d.Name] = true
	}
	for _, t := range pkg.AnonTemplates {
		have.anon[named{t.API, t.Name}] = true
	}
	for _, t := range pkg.DQTemplates {
		have.dq[named{t.API, t.Name}] = true
	}
	return have
}

func (s *Server) exportConfig(w http.ResponseWriter, r *http.Request) {
	pkg, err := readConfig(r.Context(), s.db)
	if err != nil {
		fail(w, "export configuration", err)
		return
	}
	pkg.ExportedAt = time.Now().UTC().Format(time.RFC3339)
	w.Header().Set("Cache-Control", "no-store")
	web.JSON(w, http.StatusOK, pkg)
}

// importConfig previews a package, or with apply adds what is missing in one transaction.
func (s *Server) importConfig(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Apply   bool          `json:"apply"`
		Package configPackage `json:"package"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxConfigBytes)).Decode(&in); err != nil {
		web.Error(w, http.StatusBadRequest, "invalid JSON or file too large")
		return
	}
	ctx := r.Context()
	tx, err := s.db.Begin(ctx)
	if err != nil {
		fail(w, "import configuration", err)
		return
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	current, err := readConfig(ctx, tx)
	if err != nil {
		fail(w, "import configuration", err)
		return
	}
	plan, err := planImport(in.Package, stateOf(current), time.Now())
	if err != nil {
		reportFailure(w, "import configuration", err)
		return
	}
	if in.Apply {
		if err := s.applyImport(ctx, tx, plan); err != nil {
			fail(w, "import configuration", err)
			return
		}
	}
	web.JSON(w, http.StatusOK, map[string]any{"applied": in.Apply, "items": plan.items})
}

func (s *Server) applyImport(ctx context.Context, tx pgx.Tx, p *configPlan) error {
	for _, a := range p.apis {
		fields, err := json.Marshal(a.Fields)
		if err != nil {
			return err
		}
		var released *string
		if a.Released != nil {
			b, err := json.Marshal(a.Released)
			if err != nil {
				return err
			}
			text := string(b)
			released = &text
		}
		if _, err := tx.Exec(ctx, `INSERT INTO apis (slug, name, fields, released_fields, schema_version, released_at)
			VALUES ($1, $2, $3, $4::jsonb, CASE WHEN $4::jsonb IS NULL THEN 0 ELSE 1 END,
			CASE WHEN $4::jsonb IS NULL THEN NULL ELSE now() END)`, a.Slug, a.Name, string(fields), released); err != nil {
			return err
		}
		// A new API starts empty, as when it is created by hand.
		if err := s.purgeRecords(ctx, a.Slug); err != nil {
			return err
		}
	}
	for _, r := range p.reports {
		var id int64
		if err := tx.QueryRow(ctx, `INSERT INTO reports (name, api_slug, definition) VALUES ($1, $2, $3) RETURNING id`,
			r.Name, r.API, string(r.Definition)).Scan(&id); err != nil {
			return err
		}
		p.reportIDs[r.ID] = id
	}
	for _, d := range p.dashboards {
		for i := range d.Definition.Tiles {
			if !d.Definition.Tiles[i].isFeed() {
				d.Definition.Tiles[i].ReportID = p.reportIDs[d.Definition.Tiles[i].ReportID]
			}
		}
		definition, err := json.Marshal(d.Definition)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO dashboards (name, definition) VALUES ($1, $2)`,
			d.Name, string(definition)); err != nil {
			return err
		}
	}
	for table, list := range map[string][]configTemplate{"anon_templates": p.anon, "dq_templates": p.dq} {
		for _, t := range list {
			if _, err := tx.Exec(ctx, `INSERT INTO `+table+` (name, api_slug, definition) VALUES ($1, $2, $3)`,
				t.Name, t.API, string(t.Definition)); err != nil {
				return err
			}
		}
	}
	return tx.Commit(ctx)
}
