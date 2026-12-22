// Package web holds the small HTTP helpers shared by agent and core.
package web

import (
	"crypto/subtle"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
)

// JSON writes a JSON response.
func JSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

// Error writes {"error": message}.
func Error(w http.ResponseWriter, status int, message string) {
	JSON(w, status, map[string]string{"error": message})
}

// Bearer returns the bearer token of a request, or "".
func Bearer(r *http.Request) string {
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok {
		return ""
	}
	return strings.TrimSpace(token)
}

// HasBearer reports whether the request carries the expected bearer token. An empty expected token never matches.
func HasBearer(r *http.Request, expected string) bool {
	return expected != "" && subtle.ConstantTimeCompare([]byte(Bearer(r)), []byte(expected)) == 1
}

// RequireToken lets a request through only with the expected bearer token.
func RequireToken(expected string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !HasBearer(r, expected) {
			Error(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		next(w, r)
	}
}

// MustEnv reads a required setting.
func MustEnv(name string) string {
	v := os.Getenv(name)
	if v == "" {
		log.Fatalf("missing environment variable %s", name)
	}
	return v
}

// Serve runs an HTTP server with sane timeouts.
func Serve(addr string, handler http.Handler) error {
	server := &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       60 * time.Second,
		WriteTimeout:      60 * time.Second,
	}
	log.Printf("listening on %s", addr)
	return server.ListenAndServe()
}
