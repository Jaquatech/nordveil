package main

import "testing"

func TestParseRecords(t *testing.T) {
	records, err := parseRecords([]byte(`{"id":"1","received_at":"2026-12-05 10:00:00.000","schema_version":2,` +
		`"tagged_fields":["mail"],"raw":"{\"mail\":\"<EMAIL_1>\"}"}` + "\n"))
	if err != nil || len(records) != 1 || records[0].SchemaVersion != 2 || string(records[0].Data) != `{"mail":"<EMAIL_1>"}` {
		t.Fatalf("%v %+v", err, records)
	}
}
