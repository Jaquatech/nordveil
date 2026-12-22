package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Jaquatech/nordveil/internal/web"
	"golang.org/x/crypto/bcrypt"
)

const (
	testAdminUser     = "admin"
	testPassword      = "correct horse battery"
	testAdminToken    = "admin-token-for-tests"
	testInternalToken = "internal-token-for-tests"
)

// memAuth is an in-memory AuthStore for tests. It follows the Postgres store's rules, including the last administrator.
type memAuth struct {
	mu       sync.Mutex
	nextID   int64
	users    map[string]User // by username
	sessions map[string]memSession
}

type memSession struct {
	userID    int64
	expiresAt time.Time
}

func newMemAuth() *memAuth {
	return &memAuth{users: map[string]User{}, sessions: map[string]memSession{}}
}

func (m *memAuth) UserCount(context.Context) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.users), nil
}

func (m *memAuth) CreateUser(_ context.Context, username, name, passwordHash, role string) (UserInfo, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.users[username]; ok {
		return UserInfo{}, errUsernameTaken
	}
	m.nextID++
	u := User{ID: m.nextID, Username: username, Name: name, PasswordHash: passwordHash, Role: role}
	m.users[username] = u
	return info(u), nil
}

func info(u User) UserInfo {
	return UserInfo{ID: u.ID, Username: u.Username, Name: u.Name, Role: u.Role}
}

func (m *memAuth) ListUsers(context.Context) ([]UserInfo, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []UserInfo
	for _, u := range m.users {
		out = append(out, info(u))
	}
	return out, nil
}

// byID finds a user by id. Caller holds mu.
func (m *memAuth) byID(id int64) (User, bool) {
	for _, u := range m.users {
		if u.ID == id {
			return u, true
		}
	}
	return User{}, false
}

// otherAdmins counts the administrators other than id. Caller holds mu.
func (m *memAuth) otherAdmins(id int64) int {
	n := 0
	for _, u := range m.users {
		if u.Role == roleAdmin && u.ID != id {
			n++
		}
	}
	return n
}

// dropSessions removes the sessions of a user, except keep. Caller holds mu.
func (m *memAuth) dropSessions(userID int64, keep string) {
	for h, s := range m.sessions {
		if s.userID == userID && h != keep {
			delete(m.sessions, h)
		}
	}
}

func (m *memAuth) UpdateUser(_ context.Context, id int64, c userChange) (UserInfo, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.byID(id)
	if !ok {
		return UserInfo{}, false, nil
	}
	if c.role != "" && c.role != roleAdmin && u.Role == roleAdmin && m.otherAdmins(id) == 0 {
		return UserInfo{}, false, errLastAdmin
	}
	if c.name != nil {
		u.Name = *c.name
	}
	if c.role != "" {
		u.Role = c.role
	}
	if c.passwordHash != "" {
		u.PasswordHash = c.passwordHash
	}
	m.users[u.Username] = u
	if c.role != "" || c.passwordHash != "" {
		m.dropSessions(id, c.keepSession)
	}
	return info(u), true, nil
}

func (m *memAuth) DeleteUser(_ context.Context, id int64) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.byID(id)
	if !ok {
		return false, nil
	}
	if u.Role == roleAdmin && m.otherAdmins(id) == 0 {
		return false, errLastAdmin
	}
	delete(m.users, u.Username)
	m.dropSessions(id, "")
	return true, nil
}

func (m *memAuth) UserByName(_ context.Context, username string) (User, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.users[username]
	return u, ok, nil
}

func (m *memAuth) CreateSession(_ context.Context, tokenHash string, userID int64, expiresAt time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sessions[tokenHash] = memSession{userID: userID, expiresAt: expiresAt}
	return nil
}

func (m *memAuth) SessionByHash(_ context.Context, tokenHash string) (Session, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.sessions[tokenHash]
	if !ok {
		return Session{}, false, nil
	}
	u, ok := m.byID(s.userID)
	if !ok {
		return Session{}, false, nil
	}
	return Session{UserID: u.ID, Username: u.Username, Name: u.Name, Role: u.Role, ExpiresAt: s.expiresAt}, true, nil
}

func (m *memAuth) DeleteSession(_ context.Context, tokenHash string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.sessions, tokenHash)
	return nil
}

func (m *memAuth) sessionCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.sessions)
}

// setRole changes a user's role directly in the store, as an admin elsewhere would. Tests use it to simulate a change.
func (m *memAuth) setRole(t *testing.T, username, role string) {
	t.Helper()
	m.mu.Lock()
	defer m.mu.Unlock()
	u := m.users[username]
	u.Role = role
	m.users[username] = u
}

// newTestServer returns a core with one admin user created by the real bootstrap code.
func newTestServer(t *testing.T) (*Server, *memAuth) {
	t.Helper()
	store := newMemAuth()
	if err := bootstrapAdmin(context.Background(), store, testAdminUser, testPassword); err != nil {
		t.Fatal(err)
	}
	return &Server{auth: store, adminToken: testAdminToken, internalToken: testInternalToken}, store
}

func serve(h http.Handler, req *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func loginRequest(username, password string) *http.Request {
	body, _ := json.Marshal(map[string]string{"username": username, "password": password})
	req := httptest.NewRequest(http.MethodPost, "/api/auth/login", bytes.NewReader(body))
	req.Header.Set("X-Nordveil", "1")
	req.Header.Set("Content-Type", "application/json")
	return req
}

func sessionCookie(t *testing.T, rec *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	for _, c := range rec.Result().Cookies() {
		if c.Name == sessionCookieName && c.Value != "" {
			return c
		}
	}
	t.Fatal("no session cookie in response")
	return nil
}

func signIn(t *testing.T, s *Server) *http.Cookie {
	t.Helper()
	rec := serve(s.Routes(), loginRequest(testAdminUser, testPassword))
	if rec.Code != http.StatusOK {
		t.Fatalf("login: got %d", rec.Code)
	}
	return sessionCookie(t, rec)
}

// adminStub stands in for an admin handler behind the auth wrapper.
var adminStub = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
	web.JSON(w, http.StatusOK, map[string]string{"ok": "yes"})
})

func TestLoginSetsHardenedSessionCookie(t *testing.T) {
	s, _ := newTestServer(t)
	rec := serve(s.Routes(), loginRequest(testAdminUser, testPassword))
	if rec.Code != http.StatusOK {
		t.Fatalf("got %d: %s", rec.Code, rec.Body)
	}
	if got := strings.TrimSpace(rec.Body.String()); got != `{"username":"admin","role":"admin"}` {
		t.Fatalf("body %s", got)
	}
	c := sessionCookie(t, rec)
	if !c.HttpOnly || c.SameSite != http.SameSiteStrictMode || c.Path != "/" || c.MaxAge != 12*3600 {
		t.Fatalf("cookie attributes %+v", c)
	}
	if c.Secure {
		t.Fatal("cookie is Secure without COOKIE_SECURE=true")
	}
}

func TestCookieSecureWhenConfigured(t *testing.T) {
	s, _ := newTestServer(t)
	s.cookieSecure = true
	c := sessionCookie(t, serve(s.Routes(), loginRequest(testAdminUser, testPassword)))
	if !c.Secure {
		t.Fatal("cookie is not Secure with cookieSecure set")
	}
}

func TestWrongPasswordAndUnknownUserGiveSameResponse(t *testing.T) {
	s, _ := newTestServer(t)
	h := s.Routes()
	wrongPassword := serve(h, loginRequest(testAdminUser, "not the password"))
	unknownUser := serve(h, loginRequest("nobody", testPassword))
	if wrongPassword.Code != http.StatusUnauthorized || unknownUser.Code != http.StatusUnauthorized {
		t.Fatalf("codes %d and %d, want 401", wrongPassword.Code, unknownUser.Code)
	}
	if wrongPassword.Body.String() != unknownUser.Body.String() ||
		wrongPassword.Body.String() != `{"error":"wrong username or password"}`+"\n" {
		t.Fatalf("bodies differ: %q and %q", wrongPassword.Body, unknownUser.Body)
	}
	if len(sessionCookies(wrongPassword))+len(sessionCookies(unknownUser)) != 0 {
		t.Fatal("failed login set a cookie")
	}
}

func sessionCookies(rec *httptest.ResponseRecorder) []*http.Cookie {
	var out []*http.Cookie
	for _, c := range rec.Result().Cookies() {
		if c.Name == sessionCookieName {
			out = append(out, c)
		}
	}
	return out
}

func TestSixthFailedAttemptIsRateLimited(t *testing.T) {
	s, _ := newTestServer(t)
	h := s.Routes()
	for i := 1; i <= maxFailures; i++ {
		if rec := serve(h, loginRequest(testAdminUser, "wrong password")); rec.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d: got %d, want 401", i, rec.Code)
		}
	}
	if rec := serve(h, loginRequest(testAdminUser, "wrong password")); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("6th attempt: got %d, want 429", rec.Code)
	}
	if rec := serve(h, loginRequest(testAdminUser, testPassword)); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("correct password while blocked: got %d, want 429", rec.Code)
	}
}

func TestLoginRequiresNordveilHeader(t *testing.T) {
	s, _ := newTestServer(t)
	req := loginRequest(testAdminUser, testPassword)
	req.Header.Del("X-Nordveil")
	if rec := serve(s.Routes(), req); rec.Code != http.StatusForbidden {
		t.Fatalf("got %d, want 403", rec.Code)
	}
}

func TestSessionCookieOpensAdminRoutes(t *testing.T) {
	s, _ := newTestServer(t)
	c := signIn(t, s)
	h := s.guard(roleAdmin)(adminStub)

	req := httptest.NewRequest(http.MethodGet, "/api/apis", nil)
	req.AddCookie(c)
	if rec := serve(h, req); rec.Code != http.StatusOK {
		t.Fatalf("with cookie: got %d", rec.Code)
	}
	if rec := serve(h, httptest.NewRequest(http.MethodGet, "/api/apis", nil)); rec.Code != http.StatusUnauthorized {
		t.Fatalf("no cookie: got %d, want 401", rec.Code)
	}
}

func TestBearerAdminTokenWorksWithoutNordveilHeader(t *testing.T) {
	s, _ := newTestServer(t)
	h := s.guard(roleAdmin)(adminStub)
	req := httptest.NewRequest(http.MethodPost, "/api/apis", nil)
	req.Header.Set("Authorization", "Bearer "+testAdminToken)
	if rec := serve(h, req); rec.Code != http.StatusOK {
		t.Fatalf("bearer POST: got %d, want 200", rec.Code)
	}
	bad := httptest.NewRequest(http.MethodPost, "/api/apis", nil)
	bad.Header.Set("Authorization", "Bearer wrong")
	if rec := serve(h, bad); rec.Code != http.StatusUnauthorized {
		t.Fatalf("wrong bearer: got %d, want 401", rec.Code)
	}
}

func TestCookieWriteNeedsNordveilHeader(t *testing.T) {
	s, _ := newTestServer(t)
	c := signIn(t, s)
	called := false
	h := s.guard(roleAdmin)(func(w http.ResponseWriter, r *http.Request) {
		called = true
		web.JSON(w, http.StatusCreated, map[string]string{"ok": "yes"})
	})

	noHeader := httptest.NewRequest(http.MethodPost, "/api/apis", nil)
	noHeader.AddCookie(c)
	if rec := serve(h, noHeader); rec.Code != http.StatusForbidden || called {
		t.Fatalf("cookie POST without header: got %d, handler called %v", rec.Code, called)
	}

	withHeader := httptest.NewRequest(http.MethodPost, "/api/apis", nil)
	withHeader.AddCookie(c)
	withHeader.Header.Set("X-Nordveil", "1")
	if rec := serve(h, withHeader); rec.Code != http.StatusCreated || !called {
		t.Fatalf("cookie POST with header: got %d, handler called %v", rec.Code, called)
	}
}

func TestExpiredSessionIsRejectedAndDeleted(t *testing.T) {
	s, store := newTestServer(t)
	user, _, _ := store.UserByName(context.Background(), testAdminUser)
	token := "expired-session-token"
	if err := store.CreateSession(context.Background(), sha256Hex(token), user.ID,
		time.Now().Add(-time.Second)); err != nil {
		t.Fatal(err)
	}
	c := &http.Cookie{Name: sessionCookieName, Value: token}

	req := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
	req.AddCookie(c)
	if rec := serve(s.Routes(), req); rec.Code != http.StatusUnauthorized {
		t.Fatalf("expired session on me: got %d, want 401", rec.Code)
	}
	if n := store.sessionCount(); n != 0 {
		t.Fatalf("expired session not deleted, %d left", n)
	}
}

func TestLogoutEndsSession(t *testing.T) {
	s, _ := newTestServer(t)
	h := s.Routes()
	c := signIn(t, s)

	out := httptest.NewRequest(http.MethodPost, "/api/auth/logout", nil)
	out.AddCookie(c)
	out.Header.Set("X-Nordveil", "1")
	rec := serve(h, out)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("logout: got %d, want 204", rec.Code)
	}
	if cleared := sessionCookies(rec); len(cleared) != 1 || cleared[0].MaxAge >= 0 || cleared[0].Value != "" {
		t.Fatalf("logout did not clear the cookie: %+v", cleared)
	}

	old := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
	old.AddCookie(c)
	if rec := serve(h, old); rec.Code != http.StatusUnauthorized {
		t.Fatalf("old cookie after logout: got %d, want 401", rec.Code)
	}
	admin := httptest.NewRequest(http.MethodGet, "/api/apis", nil)
	admin.AddCookie(c)
	if rec := serve(s.guard(roleAdmin)(adminStub), admin); rec.Code != http.StatusUnauthorized {
		t.Fatalf("old cookie on admin route after logout: got %d, want 401", rec.Code)
	}
}

func TestLogoutRequiresNordveilHeader(t *testing.T) {
	s, store := newTestServer(t)
	c := signIn(t, s)
	req := httptest.NewRequest(http.MethodPost, "/api/auth/logout", nil)
	req.AddCookie(c)
	if rec := serve(s.Routes(), req); rec.Code != http.StatusForbidden {
		t.Fatalf("logout without header: got %d, want 403", rec.Code)
	}
	if store.sessionCount() != 1 {
		t.Fatal("logout without header deleted the session")
	}
}

func TestSessionCookieRejectedOnInternalRoute(t *testing.T) {
	s, _ := newTestServer(t)
	c := signIn(t, s)
	req := httptest.NewRequest(http.MethodGet, "/internal/releases", nil)
	req.AddCookie(c)
	if rec := serve(s.Routes(), req); rec.Code != http.StatusUnauthorized {
		t.Fatalf("session on internal route: got %d, want 401", rec.Code)
	}
}

func TestMeReturnsSignedInUser(t *testing.T) {
	s, _ := newTestServer(t)
	h := s.Routes()
	if rec := serve(h, httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)); rec.Code != http.StatusUnauthorized {
		t.Fatalf("no cookie: got %d, want 401", rec.Code)
	}
	req := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
	req.AddCookie(signIn(t, s))
	rec := serve(h, req)
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != `{"username":"admin","role":"admin"}` {
		t.Fatalf("me: got %d %s", rec.Code, rec.Body)
	}
}

func TestBootstrapCreatesFirstUserOnly(t *testing.T) {
	ctx := context.Background()
	store := newMemAuth()
	if err := bootstrapAdmin(ctx, store, "root", "a long enough password"); err != nil {
		t.Fatal(err)
	}
	// A second start with other settings must not change the existing user.
	if err := bootstrapAdmin(ctx, store, "intruder", "another long password"); err != nil {
		t.Fatal(err)
	}
	if n, _ := store.UserCount(ctx); n != 1 {
		t.Fatalf("%d users, want 1", n)
	}
	if _, found, _ := store.UserByName(ctx, "intruder"); found {
		t.Fatal("second bootstrap created a user")
	}
	root, found, _ := store.UserByName(ctx, "root")
	if !found || bcrypt.CompareHashAndPassword([]byte(root.PasswordHash), []byte("a long enough password")) != nil {
		t.Fatal("stored hash does not match the password")
	}
}

func TestBootstrapRefusesShortPassword(t *testing.T) {
	store := newMemAuth()
	if err := bootstrapAdmin(context.Background(), store, "root", "eleven char"); err != nil {
		t.Fatal(err)
	}
	if n, _ := store.UserCount(context.Background()); n != 0 {
		t.Fatalf("%d users created with a short password", n)
	}
}

func TestBootstrapWithoutSettingsCreatesNothing(t *testing.T) {
	store := newMemAuth()
	if err := bootstrapAdmin(context.Background(), store, "root", ""); err != nil {
		t.Fatal(err)
	}
	if n, _ := store.UserCount(context.Background()); n != 0 {
		t.Fatalf("%d users created without ADMIN_PASSWORD", n)
	}
}

func TestLoginLimiterMemoryIsBounded(t *testing.T) {
	var l loginLimiter
	now := time.Now()
	for i := range maxTrackedUsers + 50 {
		l.failed("user-"+strconv.Itoa(i), now)
	}
	if n := len(l.failures); n > maxTrackedUsers {
		t.Fatalf("%d tracked usernames, limit %d", n, maxTrackedUsers)
	}
}

func TestDisplayNameCreateUpdateAndProfile(t *testing.T) {
	fx := newFixture(t)
	h := fx.s.Routes()
	const pw = "display name pw 12"
	rec := call(h, http.MethodPost, "/api/users",
		`{"username":"jan.dev","name":"  Jan Virtanen  ","password":"`+pw+`","role":"reporter"}`, fx.cookies[roleAdmin])
	if rec.Code != http.StatusCreated {
		t.Fatalf("create with name: got %d (%s)", rec.Code, rec.Body)
	}
	if !strings.Contains(rec.Body.String(), `"name":"Jan Virtanen"`) {
		t.Fatalf("trimmed name missing: %s", rec.Body)
	}

	// Sign in and verify login + /me include name.
	cookie, code := loginAs(t, fx.s, "jan.dev", pw)
	if code != http.StatusOK || cookie == nil {
		t.Fatalf("login failed: %d", code)
	}
	me := call(h, http.MethodGet, "/api/auth/me", "", cookie)
	if me.Code != http.StatusOK || !strings.Contains(me.Body.String(), `"name":"Jan Virtanen"`) {
		t.Fatalf("me missing name: %d %s", me.Code, me.Body)
	}

	// Updating only name via admin route keeps the user's session alive.
	u, _, _ := fx.store.UserByName(context.Background(), "jan.dev")
	upd := call(h, http.MethodPut, "/api/users/"+itoa(u.ID), `{"name":"Jan V."}`, fx.cookies[roleAdmin])
	if upd.Code != http.StatusOK || !strings.Contains(upd.Body.String(), `"name":"Jan V."`) {
		t.Fatalf("update name: %d %s", upd.Code, upd.Body)
	}
	me2 := call(h, http.MethodGet, "/api/auth/me", "", cookie)
	if me2.Code != http.StatusOK || !strings.Contains(me2.Body.String(), `"name":"Jan V."`) {
		t.Fatalf("session ended or name stale after name change: %d %s", me2.Code, me2.Body)
	}

	// Self-service profile update works and keeps session alive.
	prof := call(h, http.MethodPost, "/api/auth/profile", `{"name":"Jan Example"}`, cookie)
	if prof.Code != http.StatusOK || !strings.Contains(prof.Body.String(), `"name":"Jan Example"`) {
		t.Fatalf("update profile: %d %s", prof.Code, prof.Body)
	}

	// Overlong name is refused with 400.
	bad := call(h, http.MethodPost, "/api/auth/profile", `{"name":"`+strings.Repeat("a", 101)+`"}`, cookie)
	if bad.Code != http.StatusBadRequest {
		t.Fatalf("overlong name: got %d, want 400", bad.Code)
	}
}
