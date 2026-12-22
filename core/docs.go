package main

import (
	"context"
	"encoding/json"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"runtime/debug"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	nordveil "github.com/Jaquatech/nordveil"
	"github.com/Jaquatech/nordveil/internal/hyshys"
	"github.com/Jaquatech/nordveil/internal/version"
	"github.com/Jaquatech/nordveil/internal/web"
)

type docEntry struct {
	Name  string `json:"name"`
	Title string `json:"title"`
	file  string
}

type docDetail struct {
	Name     string `json:"name"`
	Title    string `json:"title"`
	Markdown string `json:"markdown"`
}

func docTitle(name, markdown string) string {
	for _, line := range strings.Split(markdown, "\n") {
		line = strings.TrimRight(line, "\r")
		if strings.HasPrefix(line, "# ") {
			if t := strings.TrimSpace(strings.TrimPrefix(line, "# ")); t != "" {
				return t
			}
		}
	}
	return name
}

func embeddedDocs() ([]docEntry, error) {
	entries := []docEntry{}
	if raw, err := nordveil.DocsFS.ReadFile("README.md"); err == nil {
		entries = append(entries, docEntry{Name: "readme", Title: docTitle("readme", string(raw)), file: "README.md"})
	}
	files, err := fs.Glob(nordveil.DocsFS, "docs/*.md")
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	for _, f := range files {
		raw, err := nordveil.DocsFS.ReadFile(f)
		if err != nil {
			continue
		}
		stem := strings.TrimSuffix(strings.TrimPrefix(f, "docs/"), ".md")
		name := strings.ToLower(stem)
		entries = append(entries, docEntry{Name: name, Title: docTitle(name, string(raw)), file: f})
	}
	return entries, nil
}

func (s *Server) listDocs(w http.ResponseWriter, _ *http.Request) {
	entries, err := embeddedDocs()
	if err != nil {
		fail(w, "list docs", err)
		return
	}
	web.JSON(w, http.StatusOK, map[string]any{"docs": entries})
}

func (s *Server) getDoc(w http.ResponseWriter, r *http.Request) {
	want := strings.ToLower(r.PathValue("name"))
	entries, err := embeddedDocs()
	if err != nil {
		fail(w, "list docs", err)
		return
	}
	for _, e := range entries {
		if e.Name == want {
			raw, err := nordveil.DocsFS.ReadFile(e.file)
			if err != nil {
				fail(w, "read doc", err)
				return
			}
			web.JSON(w, http.StatusOK, docDetail{Name: e.Name, Title: e.Title, Markdown: string(raw)})
			return
		}
	}
	web.Error(w, http.StatusNotFound, "no such document")
}

func (s *Server) getChangelog(w http.ResponseWriter, _ *http.Request) {
	raw, err := nordveil.DocsFS.ReadFile("CHANGELOG.md")
	if err != nil {
		fail(w, "read changelog", err)
		return
	}
	web.JSON(w, http.StatusOK, map[string]string{"markdown": string(raw)})
}

type agentStatus struct {
	Reachable    bool   `json:"reachable"`
	Name         string `json:"name,omitempty"`
	Version      string `json:"version,omitempty"`
	Commit       string `json:"commit,omitempty"`
	Built        string `json:"built,omitempty"`
	GoVersion    string `json:"goVersion,omitempty"`
	ReleasedAPIs *int   `json:"releasedApis,omitempty"`
	Error        string `json:"error,omitempty"`
}

type systemCounts struct {
	APIs          int64 `json:"apis"`
	ReleasedAPIs  int64 `json:"releasedApis"`
	Reports       int64 `json:"reports"`
	Dashboards    int64 `json:"dashboards"`
	Users         int64 `json:"users"`
	AnonTemplates int64 `json:"anonTemplates"`
	AnonRuns      int64 `json:"anonRuns"`
	DQTemplates   int64 `json:"dqTemplates"`
	DQRuns        int64 `json:"dqRuns"`
}

type systemRuntime struct {
	CoreListen        string        `json:"coreListen"`
	AgentHost         string        `json:"agentHost"`
	ClickHouseHost    string        `json:"clickhouseHost"`
	CookieSecure      bool          `json:"cookieSecure"`
	HysHysCatalogue   string        `json:"hyshysCatalogue"`
	PostgresVersion   string        `json:"postgresVersion"`
	PostgresBytes     int64         `json:"postgresBytes"`
	ClickHouseVersion string        `json:"clickhouseVersion"`
	ClickHouseBytes   int64         `json:"clickhouseBytes"`
	ClickHouseRecords int64         `json:"clickhouseRecords"`
	Counts            *systemCounts `json:"counts,omitempty"`
}

type licenseCount struct {
	License string `json:"license"`
	Count   int    `json:"count"`
}

type npmPkgInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	License string `json:"license"`
	Scope   string `json:"scope"`
}

type goModInfo struct {
	Name     string `json:"name"`
	Version  string `json:"version"`
	Indirect bool   `json:"indirect"`
}

type packagesInfo struct {
	Summary []licenseCount `json:"summary"`
	NPM     []npmPkgInfo   `json:"npm"`
	Go      []goModInfo    `json:"go"`
}

var (
	packagesOnce   sync.Once
	cachedPackages packagesInfo
	uiPkgVersion   string
)

func loadPackages() packagesInfo {
	packagesOnce.Do(func() {
		uiPkgVersion = version.Version
		if raw, err := nordveil.DocsFS.ReadFile("ui/package.json"); err == nil {
			var pkg struct {
				Version string `json:"version"`
			}
			if json.Unmarshal(raw, &pkg) == nil && pkg.Version != "" {
				uiPkgVersion = pkg.Version
			}
		}

		npm := []npmPkgInfo{}
		licCounts := map[string]int{}
		if raw, err := nordveil.DocsFS.ReadFile("ui/package-lock.json"); err == nil {
			var lock struct {
				Packages map[string]struct {
					Version string `json:"version"`
					License string `json:"license"`
					Dev     bool   `json:"dev"`
				} `json:"packages"`
			}
			if json.Unmarshal(raw, &lock) == nil {
				for path, meta := range lock.Packages {
					if path == "" || !strings.HasPrefix(path, "node_modules/") {
						continue
					}
					name := strings.TrimPrefix(path, "node_modules/")
					if idx := strings.LastIndex(name, "node_modules/"); idx >= 0 {
						name = name[idx+len("node_modules/"):]
					}
					lic := meta.License
					if lic == "" {
						lic = "Unknown"
					}
					scope := "runtime"
					if meta.Dev {
						scope = "dev"
					}
					npm = append(npm, npmPkgInfo{
						Name:    name,
						Version: meta.Version,
						License: lic,
						Scope:   scope,
					})
					licCounts[lic]++
				}
			}
		}
		sort.Slice(npm, func(i, j int) bool {
			if npm[i].Name != npm[j].Name {
				return npm[i].Name < npm[j].Name
			}
			return npm[i].Version < npm[j].Version
		})

		summary := make([]licenseCount, 0, len(licCounts))
		for lic, n := range licCounts {
			summary = append(summary, licenseCount{License: lic, Count: n})
		}
		sort.Slice(summary, func(i, j int) bool {
			if summary[i].Count != summary[j].Count {
				return summary[i].Count > summary[j].Count
			}
			return summary[i].License < summary[j].License
		})

		goMods := []goModInfo{}
		if bi, ok := debug.ReadBuildInfo(); ok && len(bi.Deps) > 0 {
			indirect := map[string]bool{}
			if raw, err := nordveil.DocsFS.ReadFile("go.mod"); err == nil {
				for _, line := range strings.Split(string(raw), "\n") {
					line = strings.TrimSpace(line)
					if strings.Contains(line, "// indirect") {
						fields := strings.Fields(line)
						if len(fields) >= 2 {
							indirect[fields[0]] = true
						}
					}
				}
			}
			for _, dep := range bi.Deps {
				goMods = append(goMods, goModInfo{
					Name:     dep.Path,
					Version:  dep.Version,
					Indirect: indirect[dep.Path],
				})
			}
		} else if raw, err := nordveil.DocsFS.ReadFile("go.mod"); err == nil {
			inReq := false
			for _, line := range strings.Split(string(raw), "\n") {
				trimmed := strings.TrimSpace(line)
				if strings.HasPrefix(trimmed, "require (") {
					inReq = true
					continue
				}
				if inReq && trimmed == ")" {
					inReq = false
					continue
				}
				if inReq || strings.HasPrefix(trimmed, "require ") {
					cleaned := strings.TrimPrefix(trimmed, "require ")
					isInd := strings.Contains(cleaned, "// indirect")
					cleaned = strings.Split(cleaned, "//")[0]
					fields := strings.Fields(cleaned)
					if len(fields) >= 2 {
						goMods = append(goMods, goModInfo{Name: fields[0], Version: fields[1], Indirect: isInd})
					}
				}
			}
		}
		sort.Slice(goMods, func(i, j int) bool {
			return goMods[i].Name < goMods[j].Name
		})

		cachedPackages = packagesInfo{Summary: summary, NPM: npm, Go: goMods}
	})
	return cachedPackages
}

func hostOnly(rawURL string) string {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return ""
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	return u.Host
}

func probeAgent(ctx context.Context, agentURL string) agentStatus {
	base := strings.TrimRight(strings.TrimSpace(agentURL), "/")
	if base == "" {
		return agentStatus{Reachable: false, Error: "AGENT_URL not configured"}
	}
	client := &http.Client{Timeout: 2 * time.Second}

	st := agentStatus{}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/version", nil)
	if err != nil {
		return agentStatus{Reachable: false, Error: "invalid AGENT_URL"}
	}
	resp, err := client.Do(req)
	if err != nil {
		return agentStatus{Reachable: false, Error: "agent not reachable"}
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return agentStatus{Reachable: false, Error: "agent returned " + strconv.Itoa(resp.StatusCode)}
	}
	var info version.Info
	if err := json.NewDecoder(resp.Body).Decode(&info); err != nil {
		return agentStatus{Reachable: false, Error: "invalid version response"}
	}
	st.Reachable = true
	st.Name = info.Name
	st.Version = info.Version
	st.Commit = info.Commit
	st.Built = info.Built
	st.GoVersion = info.GoVersion

	hReq, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/healthz", nil)
	if err == nil {
		if hResp, err := client.Do(hReq); err == nil {
			defer hResp.Body.Close()
			if hResp.StatusCode == http.StatusOK {
				var hb struct {
					APIs int `json:"apis"`
				}
				if json.NewDecoder(hResp.Body).Decode(&hb) == nil {
					apis := hb.APIs
					st.ReleasedAPIs = &apis
				}
			}
		}
	}
	return st
}

func (s *Server) getSystem(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	pkgs := loadPackages()
	coreInfo := version.Current("nordveil-core")
	uiInfo := version.Info{
		Name:      "nordveil-ui",
		Version:   uiPkgVersion,
		Commit:    coreInfo.Commit,
		Built:     coreInfo.Built,
		GoVersion: "",
	}

	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()

	rt := systemRuntime{
		CoreListen:      ":8080",
		AgentHost:       hostOnly(s.agentURL),
		ClickHouseHost:  hostOnly(os.Getenv("CLICKHOUSE_URL")),
		CookieSecure:    s.cookieSecure,
		HysHysCatalogue: hyshys.Source(),
	}

	if s.db != nil {
		_ = s.db.QueryRow(ctx, `SELECT current_setting('server_version')`).Scan(&rt.PostgresVersion)
		_ = s.db.QueryRow(ctx, `SELECT pg_database_size(current_database())`).Scan(&rt.PostgresBytes)
		var c systemCounts
		if err := s.db.QueryRow(ctx, `SELECT
			(SELECT count(*) FROM apis),
			(SELECT count(*) FROM apis WHERE released_at IS NOT NULL),
			(SELECT count(*) FROM reports),
			(SELECT count(*) FROM dashboards),
			(SELECT count(*) FROM users),
			(SELECT count(*) FROM anon_templates),
			(SELECT count(*) FROM anon_runs),
			(SELECT count(*) FROM dq_templates),
			(SELECT count(*) FROM dq_runs)`).Scan(
			&c.APIs, &c.ReleasedAPIs, &c.Reports, &c.Dashboards,
			&c.Users, &c.AnonTemplates, &c.AnonRuns, &c.DQTemplates, &c.DQRuns,
		); err == nil {
			rt.Counts = &c
		}
	}

	if s.ch != nil {
		if out, err := s.ch.Do(ctx, `SELECT version() AS ver FORMAT JSONEachRow`, nil, nil); err == nil {
			if rows, err := eachLine[struct {
				Ver string `json:"ver"`
			}](out); err == nil && len(rows) > 0 {
				rt.ClickHouseVersion = rows[0].Ver
			}
		}
		if out, err := s.ch.Do(ctx, `SELECT toString(sum(bytes_on_disk)) AS b, toString(sum(rows)) AS r FROM system.parts WHERE active AND table = 'records' AND database = currentDatabase() FORMAT JSONEachRow`, nil, nil); err == nil {
			if rows, err := eachLine[struct {
				B string `json:"b"`
				R string `json:"r"`
			}](out); err == nil && len(rows) > 0 {
				rt.ClickHouseBytes, _ = strconv.ParseInt(rows[0].B, 10, 64)
				rt.ClickHouseRecords, _ = strconv.ParseInt(rows[0].R, 10, 64)
			}
		}
	}

	web.JSON(w, http.StatusOK, map[string]any{
		"core":     coreInfo,
		"ui":       uiInfo,
		"agent":    probeAgent(ctx, s.agentURL),
		"runtime":  rt,
		"packages": pkgs,
	})
}
