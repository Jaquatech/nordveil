package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"log"
	"net/http"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/Jaquatech/nordveil/internal/web"
	"golang.org/x/crypto/bcrypt"
)

const (
	sessionCookieName = "nv_session"
	sessionTTL        = 12 * time.Hour
	bcryptCost        = 12
	minPasswordChars  = 12
	maxPasswordBytes  = 72 // bcrypt ignores anything after 72 bytes, so longer passwords are refused
	maxFailures       = 5  // failed sign-ins per username and window before 429
	loginWindow       = time.Minute
	maxTrackedUsers   = 10000
	badLogin          = "wrong username or password"
)

// User is an administrator who can sign in.
type User struct {
	ID           int64
	Username     string
	PasswordHash string
}

// Session is a signed-in session, found by the hash of its cookie token.
type Session struct {
	Username  string
	ExpiresAt time.Time
}

// AuthStore keeps users and sessions. Postgres implements it (auth_postgres.go); tests use an in-memory one.
type AuthStore interface {
	UserCount(ctx context.Context) (int, error)
	CreateUser(ctx context.Context, username, passwordHash string) error
	// UserByName reports found=false, with no error, when there is no such user.
	UserByName(ctx context.Context, username string) (user User, found bool, err error)
	CreateSession(ctx context.Context, tokenHash string, userID int64, expiresAt time.Time) error
	// SessionByHash reports found=false, with no error, when there is no such session.
	SessionByHash(ctx context.Context, tokenHash string) (session Session, found bool, err error)
	DeleteSession(ctx context.Context, tokenHash string) error
}

// dummyHash is compared against when the username is unknown, so unknown and wrong-password
// attempts take about the same time. It is made once, from random bytes nobody knows.
var dummyHash = sync.OnceValue(func() []byte {
	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		panic(err)
	}
	hash, err := bcrypt.GenerateFromPassword(secret, bcryptCost)
	if err != nil {
		panic(err)
	}
	return hash
})

// requireAdmin lets through a request with the ADMIN_TOKEN bearer, or with a valid session cookie.
// A cookie request that is not GET or HEAD must also send X-Nordveil: 1. Other localhost pages count
// as same-site, so SameSite alone does not stop them; a custom header forces a CORS preflight.
func (s *Server) requireAdmin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if web.HasBearer(r, s.adminToken) {
			next(w, r)
			return
		}
		_, ok, err := s.session(r)
		if err != nil {
			fail(w, "check session", err)
			return
		}
		if !ok {
			web.Error(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		if !readOnly(r) && !hasNordveilHeader(r) {
			web.Error(w, http.StatusForbidden, "X-Nordveil header required")
			return
		}
		next(w, r)
	}
}

// session returns the session named by the request cookie. An expired session is deleted and reported as not found.
func (s *Server) session(r *http.Request) (Session, bool, error) {
	c, err := r.Cookie(sessionCookieName)
	if err != nil {
		return Session{}, false, nil
	}
	hash := sha256Hex(c.Value)
	sess, found, err := s.auth.SessionByHash(r.Context(), hash)
	if err != nil || !found {
		return Session{}, false, err
	}
	if time.Now().Before(sess.ExpiresAt) {
		return sess, true, nil
	}
	if err := s.auth.DeleteSession(r.Context(), hash); err != nil {
		log.Printf("delete expired session: %v", err)
	}
	return Session{}, false, nil
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	if !hasNordveilHeader(r) {
		web.Error(w, http.StatusForbidden, "X-Nordveil header required")
		return
	}
	var in struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&in); err != nil {
		web.Error(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if in.Username == "" || in.Password == "" {
		web.Error(w, http.StatusBadRequest, "username and password are required")
		return
	}
	now := time.Now()
	if s.limiter.blocked(in.Username, now) {
		web.Error(w, http.StatusTooManyRequests, "too many failed attempts, try again in a minute")
		return
	}
	ctx := r.Context()
	user, found, err := s.auth.UserByName(ctx, in.Username)
	if err != nil {
		fail(w, "find user", err)
		return
	}
	hash := dummyHash()
	if found {
		hash = []byte(user.PasswordHash)
	}
	if bcrypt.CompareHashAndPassword(hash, []byte(in.Password)) != nil || !found {
		s.limiter.failed(in.Username, now)
		web.Error(w, http.StatusUnauthorized, badLogin)
		return
	}
	token, err := newSessionToken()
	if err != nil {
		fail(w, "new session token", err)
		return
	}
	if err := s.auth.CreateSession(ctx, sha256Hex(token), user.ID, now.Add(sessionTTL)); err != nil {
		fail(w, "create session", err)
		return
	}
	s.limiter.reset(in.Username)
	http.SetCookie(w, s.sessionCookie(token, int(sessionTTL.Seconds())))
	web.JSON(w, http.StatusOK, map[string]string{"username": user.Username})
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if !hasNordveilHeader(r) {
		web.Error(w, http.StatusForbidden, "X-Nordveil header required")
		return
	}
	if c, err := r.Cookie(sessionCookieName); err == nil {
		if err := s.auth.DeleteSession(r.Context(), sha256Hex(c.Value)); err != nil {
			fail(w, "delete session", err)
			return
		}
	}
	http.SetCookie(w, s.sessionCookie("", -1))
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	sess, ok, err := s.session(r)
	if err != nil {
		fail(w, "check session", err)
		return
	}
	if !ok {
		web.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	web.JSON(w, http.StatusOK, map[string]string{"username": sess.Username})
}

func (s *Server) sessionCookie(value string, maxAge int) *http.Cookie {
	return &http.Cookie{Name: sessionCookieName, Value: value, Path: "/", MaxAge: maxAge,
		HttpOnly: true, Secure: s.cookieSecure, SameSite: http.SameSiteStrictMode}
}

// newSessionToken returns 32 random bytes, base64url encoded. Only its hash is stored.
func newSessionToken() (string, error) {
	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(secret), nil
}

func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func hasNordveilHeader(r *http.Request) bool {
	return r.Header.Get("X-Nordveil") == "1"
}

func readOnly(r *http.Request) bool {
	return r.Method == http.MethodGet || r.Method == http.MethodHead
}

// bootstrapAdmin creates the first administrator from ADMIN_USER and ADMIN_PASSWORD, but only while no user exists.
// Existing users are never changed.
func bootstrapAdmin(ctx context.Context, store AuthStore, username, password string) error {
	if username == "" || password == "" {
		log.Print("no admin user created: set ADMIN_USER and ADMIN_PASSWORD to create one")
		return nil
	}
	n, err := store.UserCount(ctx)
	if err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	if utf8.RuneCountInString(password) < minPasswordChars || len(password) > maxPasswordBytes {
		log.Printf("no admin user created: ADMIN_PASSWORD must have at least %d characters and at most %d bytes",
			minPasswordChars, maxPasswordBytes)
		return nil
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcryptCost)
	if err != nil {
		return err
	}
	if err := store.CreateUser(ctx, username, string(hash)); err != nil {
		return err
	}
	log.Printf("admin user %s created", username)
	return nil
}

// loginLimiter counts failed sign-ins per username in one-minute windows. It is in memory and bounded by maxTrackedUsers.
// The zero value is ready to use.
type loginLimiter struct {
	mu       sync.Mutex
	failures map[string]loginCount
}

type loginCount struct {
	n     int
	since time.Time
}

func (l *loginLimiter) blocked(username string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	c, ok := l.failures[username]
	return ok && now.Sub(c.since) < loginWindow && c.n >= maxFailures
}

func (l *loginLimiter) failed(username string, now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.failures == nil {
		l.failures = map[string]loginCount{}
	}
	c, ok := l.failures[username]
	if !ok || now.Sub(c.since) >= loginWindow {
		if !ok && len(l.failures) >= maxTrackedUsers {
			l.evict(now)
		}
		c = loginCount{since: now}
	}
	c.n++
	l.failures[username] = c
}

func (l *loginLimiter) reset(username string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.failures, username)
}

// evict drops expired windows and, if the map is still full, the oldest one. Caller holds mu.
func (l *loginLimiter) evict(now time.Time) {
	oldest := ""
	for name, c := range l.failures {
		if now.Sub(c.since) >= loginWindow {
			delete(l.failures, name)
			continue
		}
		if oldest == "" || c.since.Before(l.failures[oldest].since) {
			oldest = name
		}
	}
	if len(l.failures) >= maxTrackedUsers && oldest != "" {
		delete(l.failures, oldest)
	}
}
