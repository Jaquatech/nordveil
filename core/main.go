// Core manages APIs, releases and tokens, and reads stored records.
package main

import (
	"context"
	_ "embed"
	"flag"
	"log"
	"os"
	"time"

	"github.com/Jaquatech/nordveil/internal/clickhouse"
	"github.com/Jaquatech/nordveil/internal/web"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed schema.sql
var postgresSchema string

//go:embed records.sql
var recordsSchema string

func main() {
	health := flag.Bool("health", false, "check the running service and exit")
	flag.Parse()
	if *health {
		os.Exit(web.Probe("http://127.0.0.1:8080/healthz"))
	}

	ctx := context.Background()
	db, err := pgxpool.New(ctx, web.MustEnv("DATABASE_URL"))
	if err != nil {
		log.Fatal("invalid DATABASE_URL")
	}
	ch := clickhouse.New(web.MustEnv("CLICKHOUSE_URL"), web.MustEnv("CLICKHOUSE_USER"),
		web.MustEnv("CLICKHOUSE_PASSWORD"), web.MustEnv("CLICKHOUSE_DB"))

	setup, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	if _, err := db.Exec(setup, postgresSchema); err != nil {
		log.Fatalf("postgres setup failed: %v", err)
	}
	if _, err := ch.Do(setup, recordsSchema, nil, nil); err != nil {
		log.Fatalf("clickhouse setup failed: %v", err)
	}

	auth := pgAuth{db: db}
	if err := bootstrapAdmin(setup, auth, os.Getenv("ADMIN_USER"), os.Getenv("ADMIN_PASSWORD")); err != nil {
		log.Fatalf("admin user setup failed: %v", err)
	}

	server := &Server{db: db, ch: ch, auth: auth,
		adminToken: web.MustEnv("ADMIN_TOKEN"), internalToken: web.MustEnv("INTERNAL_TOKEN"),
		agentURL:     os.Getenv("AGENT_URL"),
		cookieSecure: os.Getenv("COOKIE_SECURE") == "true", uiDir: uiDirFromEnv()}
	log.Fatal(web.Serve(":8080", server.Routes()))
}
