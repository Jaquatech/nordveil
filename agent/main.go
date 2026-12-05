// The agent is the ingest gateway: it serves the released APIs and stores records in ClickHouse.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/Jaquatech/nordveil/internal/clickhouse"
	"github.com/Jaquatech/nordveil/internal/web"
)

const insertQuery = "INSERT INTO records (api_slug, schema_version, tagged_fields, raw, data) FORMAT JSONEachRow"

func main() {
	health := flag.Bool("health", false, "check the running service and exit")
	flag.Parse()
	if *health {
		os.Exit(web.Probe("http://127.0.0.1:8080/healthz"))
	}

	ch := clickhouse.New(web.MustEnv("CLICKHOUSE_URL"), web.MustEnv("CLICKHOUSE_USER"),
		web.MustEnv("CLICKHOUSE_PASSWORD"), web.MustEnv("CLICKHOUSE_DB"))
	store := func(ctx context.Context, rows []byte) error {
		_, err := ch.Do(ctx, insertQuery, map[string]string{
			// Let ClickHouse batch small inserts, and answer only when the data is written.
			"async_insert":                    "1",
			"wait_for_async_insert":           "1",
			"type_json_skip_duplicated_paths": "1",
		}, rows)
		return err
	}

	gateway := NewGateway(store)
	go poll(gateway, web.MustEnv("CORE_URL"), web.MustEnv("INTERNAL_TOKEN"), 5*time.Second)
	log.Fatal(web.Serve(":8080", gateway.Routes()))
}

// poll keeps the released APIs up to date. On failure the last known releases stay in use.
func poll(g *Gateway, coreURL, token string, every time.Duration) {
	client := &http.Client{Timeout: 10 * time.Second}
	for {
		if err := refresh(g, client, coreURL, token); err != nil {
			log.Printf("release refresh failed: %v", err)
		}
		time.Sleep(every)
	}
}

func refresh(g *Gateway, client *http.Client, coreURL, token string) error {
	req, err := http.NewRequest(http.MethodGet, coreURL+"/internal/releases", nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("core answered %d", res.StatusCode)
	}
	var body releaseList
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		return err
	}
	g.Load(body.APIs)
	return nil
}
