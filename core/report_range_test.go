package main

import (
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"
)

// wantStatus fails unless err is a report error with the given status.
func wantStatus(t *testing.T, err error, status int) {
	t.Helper()
	var re *reportError
	if !errors.As(err, &re) || re.status != status {
		t.Fatalf("error %v, want status %d", err, status)
	}
}

// hasParam reports whether a parameter of the plan holds the value.
func hasParam(p *reportPlan, value string) bool {
	for _, v := range p.params {
		if v == value {
			return true
		}
	}
	return false
}

func helsinki(t *testing.T) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation("Europe/Helsinki")
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

// rangeReport is the count of the sales API over a range, run at now.
func rangeReport(t *testing.T, rg rangeDef, now time.Time, tz string) (*reportPlan, error) {
	t.Helper()
	def := countDef()
	def.TZ = tz
	def.Range = &rg
	return buildReportAt(def, salesFields, now)
}

func TestLastRangeCountsFromTheRun(t *testing.T) {
	now := time.Date(2026, 6, 10, 12, 0, 0, 0, time.UTC)
	p, err := rangeReport(t, rangeDef{Field: "$received", Last: &lastDef{N: 7, Unit: "day"}}, now, "")
	if err != nil {
		t.Fatal(err)
	}
	want := clockTime(time.Date(2026, 6, 3, 12, 0, 0, 0, time.UTC))
	if !hasParam(p, want) {
		t.Fatalf("no lower bound %s in the parameters", want)
	}
	if !strings.Contains(p.total, ">= toDateTime64") || strings.Contains(p.total, "< toDateTime64") {
		t.Fatal("last range must have a lower bound and no upper bound")
	}
}

func TestLastMinutesAndHoursAreExact(t *testing.T) {
	now := time.Date(2026, 6, 10, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		unit  string
		n     int
		start time.Time
	}{
		{"minute", 90, now.Add(-90 * time.Minute)},
		{"hour", 3, now.Add(-3 * time.Hour)},
	}
	for _, c := range cases {
		p, err := rangeReport(t, rangeDef{Field: "$received", Last: &lastDef{N: c.n, Unit: c.unit}}, now, "")
		if err != nil {
			t.Fatalf("%s: %v", c.unit, err)
		}
		if !hasParam(p, clockTime(c.start)) {
			t.Fatalf("%s: lower bound %s missing", c.unit, clockTime(c.start))
		}
	}
}

// Go's AddDate normalises 31 March minus one month to 3 March, because February 2026 has 28 days.
// The range uses that result as it is.
func TestLastMonthNormalisesLikeAddDate(t *testing.T) {
	hel := helsinki(t)
	now := time.Date(2026, 3, 31, 12, 0, 0, 0, hel)
	p, err := rangeReport(t, rangeDef{Field: "$received", Last: &lastDef{N: 1, Unit: "month"}}, now, "Europe/Helsinki")
	if err != nil {
		t.Fatal(err)
	}
	want := clockTime(time.Date(2026, 3, 3, 12, 0, 0, 0, hel))
	if !hasParam(p, want) {
		t.Fatalf("lower bound %s missing; AddDate gives 2026-03-03 12:00 Helsinki", want)
	}
}

// On the day the clocks go back (2026-10-25 in Helsinki) "last 1 day" keeps the wall time: 12:00 the day before.
func TestLastDayKeepsWallTimeAcrossClockChange(t *testing.T) {
	hel := helsinki(t)
	now := time.Date(2026, 10, 25, 12, 0, 0, 0, hel)
	p, err := rangeReport(t, rangeDef{Field: "$received", Last: &lastDef{N: 1, Unit: "day"}}, now, "Europe/Helsinki")
	if err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, 10, 24, 12, 0, 0, 0, hel)
	if !hasParam(p, clockTime(start)) {
		t.Fatalf("lower bound %s missing", clockTime(start))
	}
	// The day before is in summer time (+3) and the run is in winter time (+2): the span is 25 hours.
	if got := now.Sub(start); got != 25*time.Hour {
		t.Fatalf("span %v, want 25h", got)
	}
}

func TestLastRangeRejectsBadValues(t *testing.T) {
	now := time.Date(2026, 6, 10, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		name string
		rg   rangeDef
	}{
		{"n zero", rangeDef{Field: "$received", Last: &lastDef{N: 0, Unit: "day"}}},
		{"n above 10000", rangeDef{Field: "$received", Last: &lastDef{N: 10001, Unit: "minute"}}},
		{"unknown unit", rangeDef{Field: "$received", Last: &lastDef{N: 2, Unit: "year"}}},
		{"reaches before 2001", rangeDef{Field: "$received", Last: &lastDef{N: 10000, Unit: "day"}}},
		{"from and last", rangeDef{Field: "$received", From: strp("2026-01-01T00:00:00Z"), Last: &lastDef{N: 1, Unit: "day"}}},
		{"follow and last", rangeDef{Field: "$received", Follow: true, Last: &lastDef{N: 1, Unit: "day"}}},
		{"follow and from", rangeDef{Field: "$received", Follow: true, From: strp("2026-01-01T00:00:00Z")}},
		{"no mode", rangeDef{Field: "$received"}},
		{"follow on text", rangeDef{Field: "office", Follow: true}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := rangeReport(t, c.rg, now, "")
			wantStatus(t, err, http.StatusBadRequest)
		})
	}
}

func TestFollowRangeAddsNoCondition(t *testing.T) {
	now := time.Date(2026, 6, 10, 12, 0, 0, 0, time.UTC)
	p, err := rangeReport(t, rangeDef{Field: "$received", Follow: true}, now, "")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(p.total, "toDateTime64") || strings.Contains(p.sample, "toDateTime64") {
		t.Fatal("follow range without a dashboard must add no range condition")
	}
	if hasParam(p, clockTime(now)) {
		t.Fatal("follow range must not resolve a time")
	}
}

func TestFixedRangeStillBounds(t *testing.T) {
	now := time.Date(2026, 6, 10, 12, 0, 0, 0, time.UTC)
	p, err := rangeReport(t, rangeDef{Field: "$received", From: strp("2026-01-01T00:00:00Z"), To: strp("2026-02-01T00:00:00Z")}, now, "")
	if err != nil {
		t.Fatal(err)
	}
	if !hasParam(p, "2026-01-01 00:00:00.000") || !hasParam(p, "2026-02-01 00:00:00.000") {
		t.Fatal("fixed bounds missing from the parameters")
	}
	if !strings.Contains(p.total, ">= toDateTime64") || !strings.Contains(p.total, "< toDateTime64") {
		t.Fatal("fixed range needs both bounds in the SQL")
	}
}

func TestRunBodyRejectsFollow(t *testing.T) {
	def := countDef()
	_, err := applyRun(def, strings.NewReader(`{"range":{"field":"$received","follow":true}}`))
	wantStatus(t, err, http.StatusBadRequest)

	got, err := applyRun(def, strings.NewReader(`{"range":{"field":"$received","last":{"n":2,"unit":"hour"}}}`))
	if err != nil || got.Range == nil || got.Range.Last == nil {
		t.Fatalf("last range in a run body refused: %v", err)
	}
}

func TestDashboardRangeValidation(t *testing.T) {
	cases := []struct {
		name    string
		rg      *dashboardRange
		wantErr bool
	}{
		{"no range", nil, false},
		{"valid last", &dashboardRange{Last: &lastDef{N: 7, Unit: "day"}}, false},
		{"valid fixed", &dashboardRange{From: strp("2026-01-01T00:00:00Z"), To: strp("2026-02-01T00:00:00Z")}, false},
		{"fixed with from only", &dashboardRange{From: strp("2026-01-01T00:00:00Z")}, false},
		{"bad unit", &dashboardRange{Last: &lastDef{N: 7, Unit: "fortnight"}}, true},
		{"from after to", &dashboardRange{From: strp("2026-02-01T00:00:00Z"), To: strp("2026-01-01T00:00:00Z")}, true},
		{"last and fixed", &dashboardRange{Last: &lastDef{N: 1, Unit: "day"}, From: strp("2026-01-01T00:00:00Z")}, true},
		{"empty", &dashboardRange{}, true},
		{"not RFC 3339", &dashboardRange{From: strp("2026-01-01")}, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := checkDashboardDef(dashboardDef{RefreshSeconds: 0, Range: c.rg})
			if (err != nil) != c.wantErr {
				t.Fatalf("error %v, want error %v", err, c.wantErr)
			}
		})
	}
}
