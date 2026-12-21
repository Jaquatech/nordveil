package main

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Jaquatech/nordveil/internal/schema"
	"github.com/Jaquatech/nordveil/internal/tags"
	"github.com/Jaquatech/nordveil/internal/web"
	"github.com/jackc/pgx/v5"
)

const (
	defaultFeedLimit = 8
	maxFeedLimit     = 20
	maxFeedTags      = 6
	maxFeedSummary   = 3
	maxFeedTextRunes = 40
)

type feedRequest struct {
	API   string          `json:"api"`
	TZ    string          `json:"tz"`
	Range *dashboardRange `json:"range"`
	Limit int             `json:"limit"`
}

type feedField struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// feedItem is one entry in the dashboard's live "Incoming records" tile.
// Tags contain only <LABEL_N> placeholders extracted from the record; raw unmasked personal data is never returned.
// Summary holds up to 3 non-tagged reportable field values (empty for viewers).
type feedItem struct {
	API        string      `json:"api"`
	APIName    string      `json:"apiName"`
	ReceivedAt string      `json:"receivedAt"`
	Summary    []feedField `json:"summary"`
	Tags       []string    `json:"tags"`
}

type feedAPI struct {
	slug     string
	name     string
	released []schema.Field
}

type feedLine struct {
	APISlug string `json:"api_slug"`
	MS      string `json:"ms"`
	Raw     string `json:"raw"`
}

func truncateRunes(s string, max int) string {
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	r := []rune(s)
	return string(r[:max]) + "…"
}

func collectTagsFromValue(v any, seen map[string]bool, out *[]string) {
	if len(*out) >= maxFeedTags {
		return
	}
	switch val := v.(type) {
	case string:
		for _, tok := range tags.Extract(val) {
			if len(*out) >= maxFeedTags {
				return
			}
			if !seen[tok] {
				seen[tok] = true
				*out = append(*out, tok)
			}
		}
	case map[string]any:
		keys := make([]string, 0, len(val))
		for k := range val {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			collectTagsFromValue(val[k], seen, out)
		}
	case []any:
		for _, item := range val {
			collectTagsFromValue(item, seen, out)
		}
	}
}

// extractFeedItem builds a safe dashboard feed row from a raw stored record.
// Unmasked personal data and non-reportable fields never enter Summary or Tags; only <LABEL_N> tokens are extracted.
// Viewers always receive an empty Summary slice.
func extractFeedItem(raw, slug, apiName, receivedAt string, released []schema.Field, viewer bool) (feedItem, error) {
	item := feedItem{
		API:        slug,
		APIName:    apiName,
		ReceivedAt: receivedAt,
		Summary:    []feedField{},
		Tags:       []string{},
	}
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.UseNumber()
	var obj map[string]any
	if err := dec.Decode(&obj); err != nil {
		return item, err
	}

	// Extract unique <LABEL_N> placeholder tokens: declared fields first, then extra keys sorted.
	seenTags := map[string]bool{}
	declared := make(map[string]bool, len(released))
	for _, f := range released {
		declared[f.Name] = true
		if v, ok := obj[f.Name]; ok {
			collectTagsFromValue(v, seenTags, &item.Tags)
		}
	}
	extra := make([]string, 0)
	for k := range obj {
		if !declared[k] {
			extra = append(extra, k)
		}
	}
	sort.Strings(extra)
	for _, k := range extra {
		collectTagsFromValue(obj[k], seenTags, &item.Tags)
	}

	if viewer {
		return item, nil
	}

	for _, f := range released {
		if len(item.Summary) >= maxFeedSummary {
			break
		}
		if !f.Reportable || f.Type == "datetime" {
			continue
		}
		v, ok := obj[f.Name]
		if !ok || v == nil {
			continue
		}
		var text string
		switch val := v.(type) {
		case string:
			if val == "" || tags.Contains(val) {
				continue
			}
			text = truncateRunes(val, maxFeedTextRunes)
		case json.Number:
			if f.Type == "decimal" {
				decimals := 2
				if f.Decimals != nil {
					decimals = *f.Decimals
				}
				if formatted, err := formatDecimal(val.String(), decimals); err == nil {
					text = formatted
				} else {
					text = val.String()
				}
			} else {
				text = val.String()
			}
		case bool:
			text = strconv.FormatBool(val)
		default:
			continue
		}
		item.Summary = append(item.Summary, feedField{Name: f.Name, Value: text})
	}
	return item, nil
}

// dashboardFeed answers POST /api/dashboards/feed for the live "Incoming records" dashboard tile.
func (s *Server) dashboardFeed(w http.ResponseWriter, r *http.Request) {
	var in feedRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); err != nil && !errors.Is(err, io.EOF) {
		web.Error(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if in.Limit < 0 || in.Limit > maxFeedLimit {
		web.Error(w, http.StatusBadRequest, "limit must be 1 to 20")
		return
	}
	if in.Limit == 0 {
		in.Limit = defaultFeedLimit
	}
	if in.API != "" && !slugPattern.MatchString(in.API) {
		web.Error(w, http.StatusBadRequest, "invalid api slug")
		return
	}
	tz := in.TZ
	if tz == "" {
		tz = "UTC"
	}
	if tz == "Local" {
		web.Error(w, http.StatusBadRequest, "tz: unknown time zone")
		return
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		web.Error(w, http.StatusBadRequest, "tz: unknown time zone")
		return
	}
	if err := checkDashboardRange(in.Range); err != nil {
		reportFailure(w, "dashboard feed", err)
		return
	}

	rows, err := s.db.Query(r.Context(), `SELECT slug, name, released_fields FROM apis WHERE released_fields IS NOT NULL ORDER BY slug`)
	if err != nil {
		fail(w, "list apis for feed", err)
		return
	}
	apis, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (feedAPI, error) {
		var a feedAPI
		var raw []byte
		if err := row.Scan(&a.slug, &a.name, &raw); err != nil {
			return a, err
		}
		return a, json.Unmarshal(raw, &a.released)
	})
	if err != nil {
		fail(w, "list apis for feed", err)
		return
	}

	if in.API != "" {
		idx := slices.IndexFunc(apis, func(a feedAPI) bool { return a.slug == in.API })
		if idx < 0 {
			w.Header().Set("Cache-Control", "no-store")
			web.JSON(w, http.StatusOK, map[string]any{"items": []feedItem{}, "ranAt": time.Now().UTC().Format(time.RFC3339)})
			return
		}
		apis = []feedAPI{apis[idx]}
	}
	if len(apis) == 0 {
		w.Header().Set("Cache-Control", "no-store")
		web.JSON(w, http.StatusOK, map[string]any{"items": []feedItem{}, "ranAt": time.Now().UTC().Format(time.RFC3339)})
		return
	}

	bySlug := make(map[string]feedAPI, len(apis))
	q := &queryBuilder{values: map[string]string{}}
	slugParams := make([]string, 0, len(apis))
	for _, a := range apis {
		bySlug[a.slug] = a
		slugParams = append(slugParams, q.add(a.slug))
	}
	where := []string{"api_slug IN (" + strings.Join(slugParams, ", ") + ")"}

	if in.Range != nil {
		rg := rangeDef{Field: receivedField, From: in.Range.From, To: in.Range.To, Last: in.Range.Last}
		lower, upper, err := rangeBounds(rg, time.Now(), loc)
		if err != nil {
			reportFailure(w, "dashboard feed", err)
			return
		}
		if lower != nil {
			where = append(where, "received_at >= toDateTime64("+q.add(*lower)+", 3, 'UTC')")
		}
		if upper != nil {
			where = append(where, "received_at < toDateTime64("+q.add(*upper)+", 3, 'UTC')")
		}
	}

	sql := "SELECT api_slug, toString(toUnixTimestamp64Milli(received_at)) AS ms, raw FROM records WHERE " +
		strings.Join(where, " AND ") + " ORDER BY received_at DESC LIMIT {limit:UInt32} FORMAT JSONEachRow"
	params := paramsFor(sql, q.values)
	params["param_limit"] = strconv.Itoa(in.Limit)

	out, err := s.ch.Do(r.Context(), sql, params, nil)
	if err != nil {
		fail(w, "query dashboard feed", err)
		return
	}
	lines, err := eachLine[feedLine](out)
	if err != nil {
		fail(w, "parse dashboard feed", err)
		return
	}

	viewer := identityOf(r).Role == roleViewer
	items := make([]feedItem, 0, len(lines))
	for _, l := range lines {
		a, ok := bySlug[l.APISlug]
		if !ok {
			continue
		}
		ms, err := strconv.ParseInt(l.MS, 10, 64)
		if err != nil {
			fail(w, "parse feed timestamp", err)
			return
		}
		item, err := extractFeedItem(l.Raw, a.slug, a.name, time.UnixMilli(ms).UTC().Format(time.RFC3339Nano), a.released, viewer)
		if err != nil {
			fail(w, "extract feed item", err)
			return
		}
		items = append(items, item)
	}

	w.Header().Set("Cache-Control", "no-store")
	web.JSON(w, http.StatusOK, map[string]any{"items": items, "ranAt": time.Now().UTC().Format(time.RFC3339)})
}
