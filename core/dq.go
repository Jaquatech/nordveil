package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/Jaquatech/nordveil/internal/web"
)

// dqCounts are the three statuses of a set of records.
type dqCounts struct {
	OK      int64 `json:"ok"`
	Invalid int64 `json:"invalid"`
	Missing int64 `json:"missing"`
}

// dqFieldCounts are the four statuses of one field of a set of records.
type dqFieldCounts struct {
	OK      int64 `json:"ok"`
	Invalid int64 `json:"invalid"`
	Missing int64 `json:"missing"`
	Skipped int64 `json:"skipped"`
}

func (c *dqFieldCounts) set(code int, n int64) {
	switch code {
	case dqOK:
		c.OK = n
	case dqInvalid:
		c.Invalid = n
	case dqMissing:
		c.Missing = n
	default:
		c.Skipped = n
	}
}

func (c *dqFieldCounts) add(o dqFieldCounts) {
	c.OK += o.OK
	c.Invalid += o.Invalid
	c.Missing += o.Missing
	c.Skipped += o.Skipped
}

func (c *dqCounts) add(o dqCounts) {
	c.OK += o.OK
	c.Invalid += o.Invalid
	c.Missing += o.Missing
}

type dqField struct {
	Name string `json:"name"`
	dqFieldCounts
	Checks map[string]int64 `json:"checks"` // values that failed each check; checks that nothing failed are left out
}

type dqBucket struct {
	From    string                   `json:"from"`
	To      string                   `json:"to"`
	Label   string                   `json:"label"`
	Total   int64                    `json:"total"`
	Records dqCounts                 `json:"records"`
	Fields  map[string]dqFieldCounts `json:"fields"`
}

// dqResult is the answer to a check. It holds counts and the definition, never record values.
type dqResult struct {
	Definition dqDef      `json:"definition"`
	RanAt      string     `json:"ranAt"`
	Total      int64      `json:"total"`
	Records    dqCounts   `json:"records"`
	Fields     []dqField  `json:"fields"`
	Bucket     string     `json:"bucket"`
	Series     []dqBucket `json:"series"`
}

// planDQ checks a definition against the API as released now.
func (s *Server) planDQ(ctx context.Context, def dqDef, now time.Time) (*dqPlan, error) {
	released, err := s.loadReleased(ctx, def.API)
	if err != nil {
		return nil, err
	}
	return buildDQ(def, released, now)
}

// runDQ runs a check as of now: one query for the span of the matching records, one for the counts.
func (s *Server) runDQ(ctx context.Context, def dqDef, now time.Time) (dqResult, error) {
	p, err := s.planDQ(ctx, def, now)
	if err != nil {
		return dqResult{}, err
	}
	res := dqResult{Definition: p.def, RanAt: now.UTC().Truncate(time.Second).Format(time.RFC3339),
		Fields: []dqField{}, Series: []dqBucket{}}
	for _, name := range p.names {
		res.Fields = append(res.Fields, dqField{Name: name, Checks: map[string]int64{}})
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
		b, err := readDQBucket(l, p, res.Bucket)
		if err != nil {
			return res, err
		}
		res.Series = append(res.Series, b)
		res.Total += b.Total
		res.Records.add(b.Records)
		for i, name := range p.names {
			res.Fields[i].add(b.Fields[name])
			for _, bit := range p.fields[i].bits {
				n, err := parseCount(l["x"+strconv.Itoa(i)+"_"+strconv.Itoa(bit)])
				if err != nil {
					return res, err
				}
				if n > 0 {
					res.Fields[i].Checks[dqCheckNames[bit]] += n
				}
			}
		}
	}
	return res, nil
}

// readDQBucket reads one line of the series query.
func readDQBucket(l map[string]string, p *dqPlan, bucket string) (dqBucket, error) {
	b := dqBucket{Fields: map[string]dqFieldCounts{}}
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
	for code, set := range []func(int64){
		func(n int64) { b.Records.OK = n }, func(n int64) { b.Records.Invalid = n }, func(n int64) { b.Records.Missing = n }} {
		n, err := parseCount(l["r"+strconv.Itoa(code)])
		if err != nil {
			return b, err
		}
		set(n)
	}
	for i, name := range p.names {
		var c dqFieldCounts
		for code := range dqCodeNames {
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

// dqRunRequest is the body of POST /api/dq/run: a definition, or a template id with the few things to change.
type dqRunRequest struct {
	TemplateID *int64            `json:"templateId"`
	API        *string           `json:"api"`
	Rules      map[string]dqRule `json:"rules"` // ignored with a template: it keeps its own
	Range      json.RawMessage   `json:"range"` // absent keeps the template's range; null is all time
	Bucket     *string           `json:"bucket"`
	TZ         string            `json:"tz"` // ignored with a template
}

// definition returns the definition to run. base is the template's definition, used when templateId is set.
func (r dqRunRequest) definition(base *dqDef) (dqDef, error) {
	var def dqDef
	if base == nil {
		def = dqDef{Rules: r.Rules, TZ: r.TZ}
	} else {
		def = *base
	}
	if r.API != nil {
		def.API = *r.API
	}
	if r.Bucket != nil {
		def.Bucket = *r.Bucket
	}
	if base == nil || r.Range != nil {
		var rg *anonRange
		if r.Range != nil {
			if err := json.Unmarshal(r.Range, &rg); err != nil {
				return def, badReport("range: invalid")
			}
		}
		def.Range = rg
	}
	return def, nil
}

// runDQRoute answers POST /api/dq/run.
func (s *Server) runDQRoute(w http.ResponseWriter, r *http.Request) {
	var in dqRunRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<18)).Decode(&in); err != nil {
		web.Error(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	var base *dqDef
	if in.TemplateID != nil {
		def, err := s.dqTemplateDef(r.Context(), *in.TemplateID)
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
	res, err := s.runDQ(r.Context(), def, time.Now())
	if err != nil {
		reportFailure(w, "run check", err)
		return
	}
	web.JSON(w, http.StatusOK, res)
}

// dqRecordsBody is the body of POST /api/dq/records.
type dqRecordsBody struct {
	Definition dqDef   `json:"definition"`
	Status     string  `json:"status"` // ok, invalid or missing: of the record, or of the field when one is given
	Field      string  `json:"field"`
	From       *string `json:"from"`
	To         *string `json:"to"`
	Limit      *int    `json:"limit"`
	Offset     *int    `json:"offset"`
}

// checkDQRecordsBody checks everything except the definition and returns the filter.
func checkDQRecordsBody(b dqRecordsBody) (recordsFilter, error) {
	f := recordsFilter{status: b.Status, field: b.Field, limit: 50}
	if !slices.Contains(dqCodeNames[:3], b.Status) {
		return f, badReport("status must be ok, invalid or missing")
	}
	if _, ok := b.Definition.Rules[b.Field]; b.Field != "" && !ok {
		return f, badReport("field %q is not one of the check's fields", b.Field)
	}
	// The window, limit and offset are checked as in the anonymization check.
	g, err := checkRecordsBody(recordsBody{Status: "ok", From: b.From, To: b.To, Limit: b.Limit, Offset: b.Offset})
	if err != nil {
		return f, err
	}
	f.from, f.to, f.limit, f.off = g.from, g.to, g.limit, g.off
	return f, nil
}

// dqRecField is what the check found in one field of a record: its status and the checks the value failed.
type dqRecField struct {
	Status string   `json:"status"`
	Checks []string `json:"checks"`
}

// dqRecord is one stored record in the answer. This route is the one that returns record contents.
type dqRecord struct {
	ID         string                `json:"id"`
	ReceivedAt string                `json:"receivedAt"`
	Status     string                `json:"status"`
	Fields     map[string]dqRecField `json:"fields"`
	Data       json.RawMessage       `json:"data"`
}

// recordsDQRoute answers POST /api/dq/records. With /api/anon/records it is a route that returns stored records
// (admin only), and the answer is never cached.
func (s *Server) recordsDQRoute(w http.ResponseWriter, r *http.Request) {
	var in dqRecordsBody
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<18)).Decode(&in); err != nil {
		web.Error(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	filter, err := checkDQRecordsBody(in)
	if err != nil {
		reportFailure(w, "check records", err)
		return
	}
	p, err := s.planDQ(r.Context(), in.Definition, time.Now())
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
	records := []dqRecord{}
	if total > 0 {
		out, err = s.ch.Do(r.Context(), list, p.params(list), nil)
		if err != nil {
			fail(w, "read records", err)
			return
		}
		if records, err = readDQRecords(out, p.names); err != nil {
			fail(w, "read records", err)
			return
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	web.JSON(w, http.StatusOK, map[string]any{"total": total, "records": records})
}

// readDQRecords reads the lines of the list query.
func readDQRecords(out []byte, names []string) ([]dqRecord, error) {
	lines, err := eachLine[map[string]string](out)
	if err != nil {
		return nil, err
	}
	records := make([]dqRecord, 0, len(lines))
	for _, l := range lines {
		ms, err := parseCount(l["ms"])
		if err != nil {
			return nil, err
		}
		rec := dqRecord{ID: l["id"], ReceivedAt: time.UnixMilli(ms).UTC().Format(time.RFC3339Nano),
			Fields: map[string]dqRecField{}, Data: json.RawMessage(l["raw"])}
		if rec.Status, err = dqCodeName(l["rst"]); err != nil {
			return nil, err
		}
		for i, name := range names {
			status, err := dqCodeName(l["fc"+strconv.Itoa(i)])
			if err != nil {
				return nil, err
			}
			mask, err := strconv.Atoi(l["fk"+strconv.Itoa(i)])
			if err != nil {
				return nil, err
			}
			rec.Fields[name] = dqRecField{Status: status, Checks: dqChecksOf(mask)}
		}
		records = append(records, rec)
	}
	return records, nil
}

func dqCodeName(text string) (string, error) {
	n, err := strconv.Atoi(text)
	if err != nil || n < 0 || n >= len(dqCodeNames) {
		return "", errors.New("bad status code")
	}
	return dqCodeNames[n], nil
}
