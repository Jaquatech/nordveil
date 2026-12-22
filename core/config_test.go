package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Jaquatech/nordveil/internal/schema"
)

func testPackage() configPackage {
	fields := []schema.Field{{Name: "amount", Type: "number", Required: true, Reportable: true}}
	return configPackage{Format: configFormat, Version: configVersion,
		APIs: []configAPI{{Slug: "sales", Name: "Sales", Fields: fields, Released: fields}},
		Reports: []configReport{{ID: 7, Name: "Count", API: "sales",
			Definition: json.RawMessage(`{"api":"sales","tz":"UTC","measure":{"op":"count"},"chart":"bar"}`)}},
		Dashboards: []configDashboard{{Name: "Main", Definition: dashboardDef{
			Tiles: []tile{{ReportID: 7, Width: "half"}, {Kind: "feed", Width: "half"}, {ReportID: 99, Width: "full"}}}}},
	}
}

func actions(p *configPlan) string {
	var out []string
	for _, i := range p.items {
		out = append(out, i.Type+":"+i.Action)
	}
	return strings.Join(out, " ")
}

func TestPlanImportIntoEmptyEnvironment(t *testing.T) {
	p, err := planImport(testPackage(), stateOf(configPackage{}), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if got := actions(p); got != "API:add Report:add Dashboard:add" {
		t.Fatalf("actions %q: %+v", got, p.items)
	}
	if tiles := p.dashboards[0].Definition.Tiles; len(tiles) != 2 || tiles[0].ReportID != 7 || !tiles[1].isFeed() {
		t.Errorf("expected report 7 and feed tile kept, missing report left out: %+v", tiles)
	}
}

func TestPlanImportSkipsWhatExists(t *testing.T) {
	have := testPackage()
	have.Reports[0].ID = 3
	p, err := planImport(testPackage(), stateOf(have), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if got := actions(p); got != "API:skip Report:skip Dashboard:skip" {
		t.Fatalf("actions %q", got)
	}
	if p.reportIDs[7] != 3 {
		t.Errorf("existing report id: %v", p.reportIDs)
	}
}

func TestPlanImportRefusesOtherFiles(t *testing.T) {
	if _, err := planImport(configPackage{}, stateOf(configPackage{}), time.Now()); err == nil {
		t.Error("an unknown file must be refused")
	}
}

func TestConfigPackageHoldsNoSecrets(t *testing.T) {
	b, err := json.Marshal(testPackage())
	if err != nil {
		t.Fatal(err)
	}
	for _, word := range []string{"token", "password", "hash", "users"} {
		if strings.Contains(strings.ToLower(string(b)), word) {
			t.Errorf("package mentions %q", word)
		}
	}
}

func TestDemoConfigPackage(t *testing.T) {
	b, err := os.ReadFile("../docs/demo-config.json")
	if err != nil {
		t.Fatal(err)
	}
	var pkg configPackage
	if err := json.Unmarshal(b, &pkg); err != nil {
		t.Fatal(err)
	}
	p, err := planImport(pkg, stateOf(configPackage{}), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	want := "API:add API:add API:add " + strings.Repeat("Report:add ", 24) + "Dashboard:add Dashboard:add Dashboard:add " +
		"Anonymization template:add Anonymization template:add Anonymization template:add " +
		"Data quality template:add Data quality template:add Data quality template:add"
	if got := actions(p); got != want {
		t.Fatalf("actions %q, want %q: %+v", got, want, p.items)
	}
}
