package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"slices"
	"strings"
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

// The roles a user can have. The admin token counts as admin.
const (
	roleAdmin    = "admin"
	roleReporter = "reporter"
	roleViewer   = "viewer"
)

// errUsernameTaken and errLastAdmin are returned by AuthStore; handlers answer them with 409.
var (
	errUsernameTaken = errors.New("username taken")
	errLastAdmin     = errors.New("the last administrator cannot be removed or demoted")
)

// User is a user who can sign in. The password is kept only as a bcrypt hash.
type User struct {
	ID           int64
	Username     string
	Name         string
	PasswordHash string
	Role         string
}

// Session is a signed-in session, found by the hash of its cookie token. Role is read with the session on every request.
type Session struct {
	UserID    int64
	Username  string
	Name      string
	Role      string
	ExpiresAt time.Time
}

// userChange is what UpdateUser changes. A nil name or empty role/password keeps what it has.
type userChange struct {
	name         *string
	role         string
	passwordHash string
	keepSession  string // token hash of the one session that stays signed in; empty keeps none
}

// AuthStore keeps users and sessions. Postgres implements it (auth_postgres.go); tests use an in-memory one.
// Changing a role or password removes the user's sessions (but keepSession) in the same change.
type AuthStore interface {
	UserCount(ctx context.Context) (int, error)
	// CreateUser returns errUsernameTaken when the username exists.
	CreateUser(ctx context.Context, username, name, passwordHash, role string) (UserInfo, error)
	ListUsers(ctx context.Context) ([]UserInfo, error)
	// UpdateUser reports found=false, with no error, when there is no such user. It returns errLastAdmin when
	// the change would leave no administrator.
	UpdateUser(ctx context.Context, id int64, change userChange) (info UserInfo, found bool, err error)
	// DeleteUser reports found=false, with no error, when there is no such user. Errors as UpdateUser.
	DeleteUser(ctx context.Context, id int64) (found bool, err error)
	// UserByName reports found=false, with no error, when there is no such user.
	UserByName(ctx context.Context, username string) (user User, found bool, err error)
	CreateSession(ctx context.Context, tokenHash string, userID int64, expiresAt time.Time) error
	// SessionByHash reports found=false, with no error, when there is no such session.
	SessionByHash(ctx context.Context, tokenHash string) (session Session, found bool, err error)
	DeleteSession(ctx context.Context, tokenHash string) error
}

// identity is who a request is from, set by guard.
type identity struct {
	UserID   int64 // 0 for the admin token
	Username string
	Role     string
	cookie   bool // signed in with a session cookie, so writes need X-Nordveil
}

type identityKey struct{}

// identityOf returns who guard let through. It is the zero identity outside a guarded route.
func identityOf(r *http.Request) identity {
	who, _ := r.Context().Value(identityKey{}).(identity)
	return who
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

// guard returns the wrapper for a route that only the given roles may call. With no roles, nobody gets in.
// A request with the ADMIN_TOKEN bearer is an administrator. A session's role is read from the database on
// every request, so a change applies at once. Unknown roles are refused. Otherwise: 401 without a session,
// 403 with the wrong role. A cookie request that is not GET or HEAD must also send X-Nordveil: 1. Other
// localhost pages count as same-site, so SameSite alone does not stop them; a custom header forces a CORS preflight.
func (s *Server) guard(roles ...string) func(http.HandlerFunc) http.HandlerFunc {
	return func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			who, ok, err := s.identify(r)
			if err != nil {
				fail(w, "check session", err)
				return
			}
			if !ok {
				web.Error(w, http.StatusUnauthorized, "unauthorized")
				return
			}
			if !slices.Contains(roles, who.Role) || !validRole(who.Role) {
				web.Error(w, http.StatusForbidden, "forbidden")
				return
			}
			if who.cookie && !readOnly(r) && !hasNordveilHeader(r) {
				web.Error(w, http.StatusForbidden, "X-Nordveil header required")
				return
			}
			next(w, r.WithContext(context.WithValue(r.Context(), identityKey{}, who)))
		}
	}
}

// identify returns who the request is from. ok is false without a valid bearer or session.
func (s *Server) identify(r *http.Request) (identity, bool, error) {
	if web.HasBearer(r, s.adminToken) {
		return identity{Role: roleAdmin}, true, nil
	}
	sess, ok, err := s.session(r)
	if err != nil || !ok {
		return identity{}, false, err
	}
	return identity{UserID: sess.UserID, Username: sess.Username, Role: sess.Role, cookie: true}, true, nil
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

// account is who is signed in, as sign-in, me and profile reply.
type account struct {
	Username string `json:"username"`
	Name     string `json:"name,omitempty"`
	Role     string `json:"role"`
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
	web.JSON(w, http.StatusOK, account{Username: user.Username, Name: user.Name, Role: user.Role})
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
	web.JSON(w, http.StatusOK, account{Username: sess.Username, Name: sess.Name, Role: sess.Role})
}

// updateProfile lets a signed-in user update their own display name without ending their sessions.
func (s *Server) updateProfile(w http.ResponseWriter, r *http.Request) {
	sess, ok, err := s.session(r)
	if err != nil {
		fail(w, "check session", err)
		return
	}
	if !ok {
		web.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if !hasNordveilHeader(r) {
		web.Error(w, http.StatusForbidden, "X-Nordveil header required")
		return
	}
	var in struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&in); err != nil {
		web.Error(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	name, err := cleanDisplayName(in.Name)
	if err != nil {
		web.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	updated, found, err := s.auth.UpdateUser(r.Context(), sess.UserID, userChange{name: &name})
	if err != nil {
		fail(w, "update profile", err)
		return
	}
	if !found {
		web.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	web.JSON(w, http.StatusOK, account{Username: updated.Username, Name: updated.Name, Role: updated.Role})
}

// changePassword lets a signed-in user change their own password. Their other sessions end; this one stays.
// A wrong current password counts toward the sign-in rate limit. Only a session can use it, not the admin token.
func (s *Server) changePassword(w http.ResponseWriter, r *http.Request) {
	sess, ok, err := s.session(r)
	if err != nil {
		fail(w, "check session", err)
		return
	}
	if !ok {
		web.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if !hasNordveilHeader(r) {
		web.Error(w, http.StatusForbidden, "X-Nordveil header required")
		return
	}
	var in struct {
		CurrentPassword string `json:"currentPassword"`
		NewPassword     string `json:"newPassword"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&in); err != nil {
		web.Error(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if err := checkPassword(in.NewPassword); err != nil {
		web.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	now := time.Now()
	if s.limiter.blocked(sess.Username, now) {
		web.Error(w, http.StatusTooManyRequests, "too many failed attempts, try again in a minute")
		return
	}
	ctx := r.Context()
	user, found, err := s.auth.UserByName(ctx, sess.Username)
	if err != nil {
		fail(w, "find user", err)
		return
	}
	if !found {
		web.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(in.CurrentPassword)) != nil {
		s.limiter.failed(sess.Username, now)
		web.Error(w, http.StatusBadRequest, "current password is wrong")
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(in.NewPassword), bcryptCost)
	if err != nil {
		fail(w, "hash password", err)
		return
	}
	c, err := r.Cookie(sessionCookieName)
	if err != nil {
		web.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	_, found, err = s.auth.UpdateUser(ctx, user.ID, userChange{passwordHash: string(hash), keepSession: sha256Hex(c.Value)})
	if err != nil {
		fail(w, "change password", err)
		return
	}
	if !found {
		web.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	s.limiter.reset(sess.Username)
	w.WriteHeader(http.StatusNoContent)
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

// validRole reports whether role is one of the roles a user can have.
func validRole(role string) bool {
	return role == roleAdmin || role == roleReporter || role == roleViewer
}

// checkPassword checks the length rule for a new password. The error names the rule, never the password.
func checkPassword(password string) error {
	if utf8.RuneCountInString(password) < minPasswordChars || len(password) > maxPasswordBytes {
		return fmt.Errorf("password must have at least %d characters and at most %d bytes",
			minPasswordChars, maxPasswordBytes)
	}
	return nil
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
	if err := checkPassword(password); err != nil {
		log.Printf("no admin user created: ADMIN_PASSWORD: %v", err)
		return nil
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcryptCost)
	if err != nil {
		return err
	}
	name := strings.TrimSpace(os.Getenv("ADMIN_NAME"))
	if _, err := cleanDisplayName(name); err != nil {
		name = ""
	}
	if _, err := store.CreateUser(ctx, username, name, string(hash), roleAdmin); err != nil {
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
