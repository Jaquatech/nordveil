package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"time"

	"github.com/Jaquatech/nordveil/internal/hyshys"
	"github.com/Jaquatech/nordveil/internal/schema"
	"github.com/Jaquatech/nordveil/internal/tags"
	"github.com/Jaquatech/nordveil/internal/web"
	"github.com/jackc/pgx/v5"
)

// statusCounts are the four statuses of a set of records, or of one field of them.
type statusCounts struct {
	OK      int64 `json:"ok"`
	Partial int64 `json:"partial"`
	Failed  int64 `json:"failed"`
	Missing int64 `json:"missing"`
}

// set stores the count of a status code.
func (c *statusCounts) set(code int, n int64) {
	switch code {
	case codeOK:
		c.OK = n
	case codePartial:
		c.Partial = n
	case codeFailed:
		c.Failed = n
	default:
		c.Missing = n
	}
}

// tagCount says in how many records the values of a field hold a tag of the label. Known is false for a label
// that is not in the HysHys catalogue.
type tagCount struct {
	Label    string `json:"label"`
	Messages int64  `json:"messages"`
	Known    bool   `json:"known"`
}

// leakCount says in how many records a failed or partly anonymized value matches the pattern of the detector
// of the label. The pattern alone: the value may not be what it looks like.
type leakCount struct {
	Label    string `json:"label"`
	Messages int64  `json:"messages"`
}

type anonField struct {
	Name string `json:"name"`
	statusCounts
	WrongLabel int64       `json:"wrongLabel"` // values of only tags where some tag type is not expected
	Labels     []tagCount  `json:"labels"`
	Leaks      []leakCount `json:"leaks"`
}

type anonBucket struct {
	From    string                  `json:"from"`
	To      string                  `json:"to"`
	Label   string                  `json:"label"`
	Total   int64                   `json:"total"`
	Records statusCounts            `json:"records"`
	Fields  map[string]statusCounts `json:"fields"`
}

// anonResult is the answer to a check. It holds counts and the definition, never record values.
type anonResult struct {
	Definition anonDef      `json:"definition"`
	RanAt      string       `json:"ranAt"`
	Total      int64        `json:"total"`
	Records    statusCounts `json:"records"`
	Fields     []anonField  `json:"fields"`
	Bucket     string       `json:"bucket"`
	Series     []anonBucket `json:"series"`
}

// loadReleased reads the released fields of an API. An unknown API is a 404.
func (s *Server) loadReleased(ctx context.Context, slug string) ([]schema.Field, error) {
	if !slugPattern.MatchString(slug) {
		return nil, notFound
	}
	var released []byte
	err := s.db.QueryRow(ctx, `SELECT released_fields FROM apis WHERE slug = $1`, slug).Scan(&released)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, notFound
	}
	if err != nil {
		return nil, err
	}
	var fields []schema.Field
	if released != nil {
		if err := json.Unmarshal(released, &fields); err != nil {
			return nil, err
		}
	}
	return fields, nil
}

// planAnon checks a definition against the API as released now.
func (s *Server) planAnon(ctx context.Context, def anonDef, now time.Time) (*anonPlan, error) {
	released, err := s.loadReleased(ctx, def.API)
	if err != nil {
		return nil, err
	}
	return buildAnon(def, released, now)
}

func parseCount(text string) (int64, error) { return strconv.ParseInt(text, 10, 64) }

// runAnon runs a check as of now: one query for the span of the matching records, one for the counts.
func (s *Server) runAnon(ctx context.Context, def anonDef, now time.Time) (anonResult, error) {
	p, err := s.planAnon(ctx, def, now)
	if err != nil {
		return anonResult{}, err
	}
	res := anonResult{Definition: p.def, RanAt: now.UTC().Truncate(time.Second).Format(time.RFC3339),
		Fields: []anonField{}, Series: []anonBucket{}}
	for _, name := range p.def.Fields {
		res.Fields = append(res.Fields, anonField{Name: name, Labels: []tagCount{}, Leaks: []leakCount{}})
	}

	sql := p.spanSQL()
	out, err := s.ch.Do(ctx, sql, p.params(sql), nil)
	if err != nil {
		return res, err
	}
	spans, err := eachLine[map[string]string](out)
	if err != nil || len(spans) != 1 {
		return res, errors.New("span query: unexpected answer")
	}
	total, err := parseCount(spans[0]["cnt"])
	if err != nil {
		return res, err
	}
	if total == 0 {
		res.Bucket = chooseBucket(p.def.Bucket, now, now, p.loc)
		return res, nil
	}
	firstMs, err1 := parseCount(spans[0]["first"])
	lastMs, err2 := parseCount(spans[0]["last"])
	if err1 != nil || err2 != nil {
		return res, errors.New("span query: unexpected answer")
	}
	res.Bucket = chooseBucket(p.def.Bucket, time.UnixMilli(firstMs), time.UnixMilli(lastMs), p.loc)

	sql = p.seriesSQL(res.Bucket)
	out, err = s.ch.Do(ctx, sql, p.params(sql), nil)
	if err != nil {
		return res, err
	}
	lines, err := eachLine[map[string]string](out)
	if err != nil {
		return res, err
	}
	for _, l := range lines {
		b, err := readBucket(l, p, res.Bucket)
		if err != nil {
			return res, err
		}
		res.Series = append(res.Series, b)
		res.Total += b.Total
		res.Records.add(b.Records)
		for i, name := range p.def.Fields {
			res.Fields[i].add(b.Fields[name])
			wrong, err := parseCount(l["w"+strconv.Itoa(i)])
			if err != nil {
				return res, err
			}
			res.Fields[i].WrongLabel += wrong
		}
	}

	// One more query for the tag types and the possible leaks of every field.
	sql = p.tagsSQL()
	out, err = s.ch.Do(ctx, sql, p.params(sql), nil)
	if err != nil {
		return res, err
	}
	rows, err := eachLine[map[string]string](out)
	if err != nil {
		return res, err
	}
	return res, readTagRows(rows, res.Fields)
}

// readTagRows adds the rows of the tags query to the fields: the tag labels (known or not) and the leaks.
func readTagRows(rows []map[string]string, fields []anonField) error {
	for _, row := range rows {
		i, err1 := strconv.Atoi(row["fi"])
		kind, err2 := strconv.Atoi(row["kd"])
		n, err3 := parseCount(row["n"])
		if err1 != nil || err2 != nil || err3 != nil || i < 0 || i >= len(fields) {
			return errors.New("tags query: unexpected answer")
		}
		label := row["lb"]
		switch kind {
		case kindTag:
			_, known := hyshys.Lookup(label)
			fields[i].Labels = append(fields[i].Labels, tagCount{Label: label, Messages: n, Known: known})
		case kindLeak:
			if len(fields[i].Leaks) < anonMaxLeaks {
				fields[i].Leaks = append(fields[i].Leaks, leakCount{Label: label, Messages: n})
			}
		default:
			return errors.New("tags query: unexpected answer")
		}
	}
	return nil
}

func (c *statusCounts) add(o statusCounts) {
	c.OK += o.OK
	c.Partial += o.Partial
	c.Failed += o.Failed
	c.Missing += o.Missing
}

// readBucket reads one line of the series query.
func readBucket(l map[string]string, p *anonPlan, bucket string) (anonBucket, error) {
	b := anonBucket{Fields: map[string]statusCounts{}}
	sec, err := parseCount(l["b"])
	if err != nil {
		return b, err
	}
	if b.Total, err = parseCount(l["t"]); err != nil {
		return b, err
	}
	start := time.Unix(sec, 0)
	b.From = start.UTC().Format(time.RFC3339)
	b.To = bucketEnd(start, bucket, p.loc).UTC().Format(time.RFC3339)
	b.Label = bucketLabel(start, bucket, p.loc)
	for code := range codeNames {
		n, err := parseCount(l["r"+strconv.Itoa(code)])
		if err != nil {
			return b, err
		}
		b.Records.set(code, n)
	}
	for i, name := range p.def.Fields {
		var c statusCounts
		for code := range codeNames {
			n, err := parseCount(l["f"+strconv.Itoa(i)+"_"+strconv.Itoa(code)])
			if err != nil {
				return b, err
			}
			c.set(code, n)
		}
		b.Fields[name] = c
	}
	return b, nil
}

// runRequest is the body of POST /api/anon/run: a definition, or a template id with the few things to change.
type runRequest struct {
	TemplateID *int64              `json:"templateId"`
	API        *string             `json:"api"`
	Fields     []string            `json:"fields"`
	Range      json.RawMessage     `json:"range"` // absent keeps the template's range; null is all time
	Bucket     *string             `json:"bucket"`
	TZ         string              `json:"tz"`
	Expect     map[string][]string `json:"expect"` // ignored with a template: it keeps its own
}

// definition returns the definition to run. base is the template's definition, used when templateId is set.
func (r runRequest) definition(base *anonDef) (anonDef, error) {
	if base == nil {
		def := anonDef{Fields: r.Fields, TZ: r.TZ, Expect: r.Expect}
		if r.API != nil {
			def.API = *r.API
		}
		if r.Bucket != nil {
			def.Bucket = *r.Bucket
		}
		return def, decodeRange(r.Range, &def)
	}
	def := *base
	if r.API != nil {
		def.API = *r.API
	}
	if r.Bucket != nil {
		def.Bucket = *r.Bucket
	}
	if r.Range != nil {
		return def, decodeRange(r.Range, &def)
	}
	return def, nil
}

func decodeRange(raw json.RawMessage, def *anonDef) error {
	if raw == nil {
		return nil
	}
	var rg *anonRange
	if err := json.Unmarshal(raw, &rg); err != nil {
		return badReport("range: invalid")
	}
	def.Range = rg
	return nil
}

// labelsRoute answers GET /api/anon/labels: the HysHys catalogue. It never changes while the server runs.
func labelsRoute(w http.ResponseWriter, _ *http.Request) {
	// web.JSON forbids caching, so this reply is written here.
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "max-age=3600")
	_ = json.NewEncoder(w).Encode(map[string]any{"source": hyshys.Source(), "labels": hyshys.Catalogue()})
}

// runAnonRoute answers POST /api/anon/run.
func (s *Server) runAnonRoute(w http.ResponseWriter, r *http.Request) {
	var in runRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<18)).Decode(&in); err != nil {
		web.Error(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	var base *anonDef
	if in.TemplateID != nil {
		def, err := s.templateDef(r.Context(), *in.TemplateID)
		if err != nil {
			reportFailure(w, "find template", err)
			return
		}
		base = &def
	}
	def, err := in.definition(base)
	if err != nil {
		reportFailure(w, "read check", err)
		return
	}
	res, err := s.runAnon(r.Context(), def, time.Now())
	if err != nil {
		reportFailure(w, "run check", err)
		return
	}
	web.JSON(w, http.StatusOK, res)
}

// recordsBody is the body of POST /api/anon/records.
type recordsBody struct {
	Definition anonDef `json:"definition"`
	Status     string  `json:"status"`
	Field      string  `json:"field"`
	From       *string `json:"from"`
	To         *string `json:"to"`
	Limit      *int    `json:"limit"`
	Offset     *int    `json:"offset"`
}

// checkRecordsBody checks everything except the definition and returns the filter.
func checkRecordsBody(b recordsBody) (recordsFilter, error) {
	f := recordsFilter{status: b.Status, field: b.Field, limit: 50}
	if !slices.Contains(codeNames, b.Status) {
		return f, badReport("status must be failed, partial, missing or ok")
	}
	if b.Field != "" && !slices.Contains(b.Definition.Fields, b.Field) {
		return f, badReport("field %q is not one of the check's fields", b.Field)
	}
	if b.Limit != nil {
		if *b.Limit < 1 || *b.Limit > 100 {
			return f, badReport("limit must be 1 to 100")
		}
		f.limit = *b.Limit
	}
	if b.Offset != nil {
		if *b.Offset < 0 || *b.Offset > 10000 {
			return f, badReport("offset must be 0 to 10000")
		}
		f.off = *b.Offset
	}
	for i, text := range []*string{b.From, b.To} {
		if text == nil {
			continue
		}
		t, err := time.Parse(time.RFC3339, *text)
		if err != nil {
			return f, badReport("from and to must be RFC 3339 times")
		}
		if i == 0 {
			f.from = &t
		} else {
			f.to = &t
		}
	}
	if f.from != nil && f.to != nil && f.from.After(*f.to) {
		return f, badReport("from is after to")
	}
	return f, nil
}

// anonRecField is what the check found in one chosen field of a record: its status, the labels of the tags in
// its value, and for a failed or partly anonymized value the personal data types that look present.
type anonRecField struct {
	Status   string       `json:"status"`
	Labels   []string     `json:"labels"`
	Detected []hyshys.Hit `json:"detected"`
}

// anonRecord is one stored record in the answer. This route is the one that returns record contents.
type anonRecord struct {
	ID         string                  `json:"id"`
	ReceivedAt string                  `json:"receivedAt"`
	Status     string                  `json:"status"`
	Fields     map[string]anonRecField `json:"fields"`
	Data       json.RawMessage         `json:"data"`
}

var tagPattern = regexp.MustCompile(tags.PlaceholderPattern)

// describeField reads the labels and the detected personal data of a field value. The value is never kept:
// only labels come out. Tags are taken out before detecting, so they are not mistaken for data.
func describeField(status, value string) anonRecField {
	f := anonRecField{Status: status, Labels: hyshys.TagLabels(value), Detected: []hyshys.Hit{}}
	if f.Labels == nil {
		f.Labels = []string{}
	}
	if status == "failed" || status == "partial" {
		if hits := hyshys.Detect(tagPattern.ReplaceAllString(value, " ")); hits != nil {
			f.Detected = hits
		}
	}
	return f
}

// recordsAnonRoute answers POST /api/anon/records. It is the one route that returns stored records (admin only),
// and the answer is never cached.
func (s *Server) recordsAnonRoute(w http.ResponseWriter, r *http.Request) {
	var in recordsBody
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<18)).Decode(&in); err != nil {
		web.Error(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	filter, err := checkRecordsBody(in)
	if err != nil {
		reportFailure(w, "check records", err)
		return
	}
	p, err := s.planAnon(r.Context(), in.Definition, time.Now())
	if err != nil {
		reportFailure(w, "plan records", err)
		return
	}
	list, count := p.recordsSQL(filter)
	out, err := s.ch.Do(r.Context(), count, p.params(count), nil)
	if err != nil {
		fail(w, "count records", err)
		return
	}
	counts, err := eachLine[map[string]string](out)
	if err != nil || len(counts) != 1 {
		fail(w, "count records", errors.New("unexpected answer"))
		return
	}
	total, err := parseCount(counts[0]["cnt"])
	if err != nil {
		fail(w, "count records", err)
		return
	}
	records := []anonRecord{}
	if total > 0 {
		out, err = s.ch.Do(r.Context(), list, p.params(list), nil)
		if err != nil {
			fail(w, "read records", err)
			return
		}
		if records, err = readAnonRecords(out, p.def.Fields); err != nil {
			fail(w, "read records", err)
			return
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	web.JSON(w, http.StatusOK, map[string]any{"total": total, "records": records})
}

// readAnonRecords reads the lines of the list query.
func readAnonRecords(out []byte, fields []string) ([]anonRecord, error) {
	lines, err := eachLine[map[string]string](out)
	if err != nil {
		return nil, err
	}
	records := make([]anonRecord, 0, len(lines))
	for _, l := range lines {
		ms, err := parseCount(l["ms"])
		if err != nil {
			return nil, err
		}
		rec := anonRecord{ID: l["id"], ReceivedAt: time.UnixMilli(ms).UTC().Format(time.RFC3339Nano),
			Fields: map[string]anonRecField{}, Data: json.RawMessage(l["raw"])}
		if rec.Status, err = codeName(l["rst"]); err != nil {
			return nil, err
		}
		var data map[string]json.RawMessage
		_ = json.Unmarshal(rec.Data, &data) // a record that is not an object has no field values to read
		for i, name := range fields {
			status, err := codeName(l["fc"+strconv.Itoa(i)])
			if err != nil {
				return nil, err
			}
			var value string
			_ = json.Unmarshal(data[name], &value) // not a string: no value to read
			rec.Fields[name] = describeField(status, value)
		}
		records = append(records, rec)
	}
	return records, nil
}

func codeName(text string) (string, error) {
	n, err := strconv.Atoi(text)
	if err != nil || n < 0 || n >= len(codeNames) {
		return "", errors.New("bad status code")
	}
	return codeNames[n], nil
}
