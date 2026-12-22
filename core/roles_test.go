package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Jaquatech/nordveil/internal/schema"
	"golang.org/x/crypto/bcrypt"
)

// Role sets as the table in AGENTS.md states them. The route test checks the code against these.
var (
	testAdmins   = []string{roleAdmin}
	testBuilders = []string{roleAdmin, roleReporter}
	testEveryone = []string{roleAdmin, roleReporter, roleViewer}
	testRoles    = []string{roleAdmin, roleReporter, roleViewer}
)

// routeRoles lists which roles may call each guarded route.
var routeRoles = map[string][]string{
	"GET /api/apis":                       testEveryone,
	"POST /api/apis":                      testAdmins,
	"PUT /api/apis/{slug}":                testAdmins,
	"DELETE /api/apis/{slug}":             testAdmins,
	"POST /api/apis/{slug}/release":       testAdmins,
	"GET /api/apis/{slug}/tokens":         testAdmins,
	"POST /api/apis/{slug}/tokens":        testAdmins,
	"DELETE /api/apis/{slug}/tokens/{id}": testAdmins,
	"GET /api/apis/{slug}/records":        testAdmins,
	"GET /api/apis/{slug}/quality":        testAdmins,
	"POST /api/reports/query":             testBuilders,
	"GET /api/reports":                    testEveryone,
	"POST /api/reports":                   testBuilders,
	"PUT /api/reports/{id}":               testBuilders,
	"DELETE /api/reports/{id}":            testBuilders,
	"POST /api/reports/{id}/run":          testEveryone,
	"GET /api/dashboards":                 testEveryone,
	"POST /api/dashboards":                testBuilders,
	"POST /api/dashboards/feed":           testEveryone,
	"GET /api/dashboards/{id}":            testEveryone,
	"PUT /api/dashboards/{id}":            testBuilders,
	"DELETE /api/dashboards/{id}":         testBuilders,
	"GET /api/anon/labels":                testEveryone,
	"POST /api/anon/run":                  testAdmins,
	"POST /api/anon/records":              testAdmins,
	"GET /api/anon/templates":             testAdmins,
	"POST /api/anon/templates":            testAdmins,
	"PUT /api/anon/templates/{id}":        testAdmins,
	"DELETE /api/anon/templates/{id}":     testAdmins,
	"GET /api/anon/runs":                  testEveryone,
	"POST /api/anon/runs":                 testAdmins,
	"GET /api/anon/runs/{id}":             testEveryone,
	"DELETE /api/anon/runs/{id}":          testAdmins,
	"GET /api/config/export":              testAdmins,
	"POST /api/config/import":             testAdmins,
	"GET /api/docs":                       testAdmins,
	"GET /api/docs/{name}":                testAdmins,
	"GET /api/changelog":                  testAdmins,
	"GET /api/system":                     testAdmins,
	"POST /api/dq/run":                    testAdmins,
	"POST /api/dq/records":                testAdmins,
	"POST /api/dq/suggest":                testAdmins,
	"GET /api/dq/templates":               testAdmins,
	"POST /api/dq/templates":              testAdmins,
	"PUT /api/dq/templates/{id}":          testAdmins,
	"DELETE /api/dq/templates/{id}":       testAdmins,
	"GET /api/dq/runs":                    testEveryone,
	"POST /api/dq/runs":                   testAdmins,
	"GET /api/dq/runs/{id}":               testEveryone,
	"DELETE /api/dq/runs/{id}":            testAdmins,
	"GET /api/users":                      testAdmins,
	"POST /api/users":                     testAdmins,
	"PUT /api/users/{id}":                 testAdmins,
	"DELETE /api/users/{id}":              testAdmins,
}

// okStub stands in for a handler behind a guard.
var okStub = adminStub

// fixture is a store with the bootstrap admin, one reporter and one viewer, and a session cookie for each.
type fixture struct {
	s       *Server
	store   *memAuth
	cookies map[string]*http.Cookie // by role
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	s, store := newTestServer(t)
	fx := fixture{s: s, store: store, cookies: map[string]*http.Cookie{}}
	fx.cookies[roleAdmin] = fx.session(t, testAdminUser)
	for _, role := range []string{roleReporter, roleViewer} {
		name := role + "-user"
		if _, err := store.CreateUser(context.Background(), name, "", "not-used", role); err != nil {
			t.Fatal(err)
		}
		fx.cookies[role] = fx.session(t, name)
	}
	return fx
}

// session creates a session for a user directly in the store, without a sign-in.
func (fx fixture) session(t *testing.T, username string) *http.Cookie {
	t.Helper()
	ctx := context.Background()
	u, found, err := fx.store.UserByName(ctx, username)
	if err != nil || !found {
		t.Fatalf("no user %s", username)
	}
	token, err := newSessionToken()
	if err != nil {
		t.Fatal(err)
	}
	if err := fx.store.CreateSession(ctx, sha256Hex(token), u.ID, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	return &http.Cookie{Name: sessionCookieName, Value: token}
}

// call sends a request with the X-Nordveil header and, if given, the cookie.
func call(h http.Handler, method, path, body string, cookie *http.Cookie) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("X-Nordveil", "1")
	req.Header.Set("Content-Type", "application/json")
	if cookie != nil {
		req.AddCookie(cookie)
	}
	return serve(h, req)
}

// minHash is a bcrypt hash at the lowest cost, so tests that only need a password check stay fast.
func minHash(t *testing.T, password string) string {
	t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	return string(hash)
}

// routePath fills the path parameters of a route pattern with sample values.
func routePath(pattern string) (method, path string) {
	method, path, _ = strings.Cut(pattern, " ")
	path = strings.NewReplacer("{slug}", "sales", "{id}", "1").Replace(path)
	return method, path
}

func TestRouteTableMatchesRoleMatrix(t *testing.T) {
	seen := map[string]bool{}
	for _, rt := range (&Server{}).apiRoutes() {
		want, ok := routeRoles[rt.pattern]
		if !ok {
			t.Errorf("route %s is not in the role matrix", rt.pattern)
			continue
		}
		seen[rt.pattern] = true
		if len(rt.roles) != len(want) {
			t.Errorf("route %s: roles %v, want %v", rt.pattern, rt.roles, want)
			continue
		}
		for _, role := range want {
			if !slices.Contains(rt.roles, role) {
				t.Errorf("route %s: roles %v, want %v", rt.pattern, rt.roles, want)
			}
		}
	}
	for pattern := range routeRoles {
		if !seen[pattern] {
			t.Errorf("matrix route %s is not served", pattern)
		}
	}
}

// Each role against each route, behind the guard that the route uses: 403 unless the role is listed, 200 if it is.
func TestGuardPerRoleAndRoute(t *testing.T) {
	fx := newFixture(t)
	for _, rt := range fx.s.apiRoutes() {
		method, _ := routePath(rt.pattern)
		h := fx.s.guard(rt.roles...)(okStub)
		for _, role := range testRoles {
			wantStatus := http.StatusForbidden
			if slices.Contains(routeRoles[rt.pattern], role) {
				wantStatus = http.StatusOK
			}
			rec := call(h, method, "/", "", fx.cookies[role])
			if rec.Code != wantStatus {
				t.Errorf("%s as %s: got %d, want %d", rt.pattern, role, rec.Code, wantStatus)
			}
		}
		if rec := call(h, method, "/", "", nil); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s without a session: got %d, want 401", rt.pattern, rec.Code)
		}
		bearer := httptest.NewRequest(method, "/", nil)
		bearer.Header.Set("Authorization", "Bearer "+testAdminToken)
		if rec := serve(h, bearer); rec.Code != http.StatusOK {
			t.Errorf("%s with the admin token: got %d, want 200", rt.pattern, rec.Code)
		}
	}
}

// Through the real Routes: a role not listed for a route is refused before any handler runs, so no database is needed.
func TestRoutesRefuseUnlistedRolesBeforeHandler(t *testing.T) {
	fx := newFixture(t)
	h := fx.s.Routes()
	for pattern, allowed := range routeRoles {
		method, path := routePath(pattern)
		for _, role := range testRoles {
			if slices.Contains(allowed, role) {
				continue
			}
			if rec := call(h, method, path, "", fx.cookies[role]); rec.Code != http.StatusForbidden {
				t.Errorf("%s as %s: got %d, want 403", pattern, role, rec.Code)
			}
		}
		if rec := call(h, method, path, "", nil); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s without a session: got %d, want 401", pattern, rec.Code)
		}
	}
}

func TestDenyByDefaultWithNoRoles(t *testing.T) {
	fx := newFixture(t)
	h := fx.s.guard()(okStub)
	if rec := call(h, http.MethodGet, "/", "", fx.cookies[roleAdmin]); rec.Code != http.StatusForbidden {
		t.Fatalf("admin session on a route with no roles: got %d, want 403", rec.Code)
	}
	bearer := httptest.NewRequest(http.MethodGet, "/", nil)
	bearer.Header.Set("Authorization", "Bearer "+testAdminToken)
	if rec := serve(h, bearer); rec.Code != http.StatusForbidden {
		t.Fatalf("admin token on a route with no roles: got %d, want 403", rec.Code)
	}
}

func TestUnknownRoleIsDenied(t *testing.T) {
	fx := newFixture(t)
	if _, err := fx.store.CreateUser(context.Background(), "odd", "", "not-used", "owner"); err != nil {
		t.Fatal(err)
	}
	cookie := fx.session(t, "odd")
	h := fx.s.guard(testEveryone...)(okStub)
	if rec := call(h, http.MethodGet, "/", "", cookie); rec.Code != http.StatusForbidden {
		t.Fatalf("role owner: got %d, want 403", rec.Code)
	}
}

func TestRoleIsReadEachRequest(t *testing.T) {
	fx := newFixture(t)
	h := fx.s.guard(testBuilders...)(okStub)
	viewer := fx.cookies[roleViewer]
	if rec := call(h, http.MethodPost, "/", "", viewer); rec.Code != http.StatusForbidden {
		t.Fatalf("viewer before promotion: got %d, want 403", rec.Code)
	}
	user, _, _ := fx.store.UserByName(context.Background(), "viewer-user")
	fx.store.setRole(t, user.Username, roleReporter)
	if rec := call(h, http.MethodPost, "/", "", viewer); rec.Code != http.StatusOK {
		t.Fatalf("same session after promotion to reporter: got %d, want 200", rec.Code)
	}
}

func TestCookieWritesNeedNordveilHeader(t *testing.T) {
	fx := newFixture(t)
	h := fx.s.guard(testAdmins...)(okStub)
	noHeader := httptest.NewRequest(http.MethodPost, "/", nil)
	noHeader.AddCookie(fx.cookies[roleAdmin])
	if rec := serve(h, noHeader); rec.Code != http.StatusForbidden {
		t.Fatalf("cookie POST without header: got %d, want 403", rec.Code)
	}
	get := httptest.NewRequest(http.MethodGet, "/", nil)
	get.AddCookie(fx.cookies[roleAdmin])
	if rec := serve(h, get); rec.Code != http.StatusOK {
		t.Fatalf("cookie GET without header: got %d, want 200", rec.Code)
	}
}

func TestBearerNeedsTheRightToken(t *testing.T) {
	fx := newFixture(t)
	h := fx.s.guard(testAdmins...)(okStub)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer wrong")
	if rec := serve(h, req); rec.Code != http.StatusUnauthorized {
		t.Fatalf("wrong bearer: got %d, want 401", rec.Code)
	}
}

func TestCheckUsername(t *testing.T) {
	cases := map[string]bool{
		"ab":                    false, // too short
		"abc":                   true,
		"a.b_c-d":               true,
		strings.Repeat("a", 64): true,
		strings.Repeat("a", 65): false,
		"has space":             false,
		"emoji-😀":               false,
		"semi;colon":            false,
		"":                      false,
	}
	for name, ok := range cases {
		if err := checkUsername(name); (err == nil) != ok {
			t.Errorf("checkUsername(%q): err %v, want ok=%v", name, err, ok)
		}
	}
}

func TestCheckPassword(t *testing.T) {
	cases := map[string]bool{
		"eleven char":           false,
		"twelve chars":          true,
		strings.Repeat("x", 72): true,
		strings.Repeat("x", 73): false,
		// 12 characters but more than 72 bytes: refused.
		strings.Repeat("é", 12) + strings.Repeat("x", 48): true,
		strings.Repeat("é", 40):                           false,
	}
	for pw, ok := range cases {
		if err := checkPassword(pw); (err == nil) != ok {
			t.Errorf("checkPassword(len %d bytes): err %v, want ok=%v", len(pw), err, ok)
		}
	}
}

func TestApplyRunChangesOnlyTZAndRange(t *testing.T) {
	from := "2026-01-01T00:00:00Z"
	saved := reportDef{API: "sales", TZ: "UTC", Measure: measureDef{Op: "count"}, Chart: "number",
		Filters: []filterDef{{Field: "amount", Op: "gte", Values: []string{"15"}}},
		Range:   &rangeDef{Field: "$received", From: &from}}
	cases := []struct {
		name     string
		body     string
		tz       string
		filters  int
		rangeNil bool
		rangeTo  string // From of the range, when it is kept
		wantErr  bool
	}{
		{name: "empty body keeps all", body: "", tz: "UTC", filters: 1, rangeTo: from},
		{name: "tz replaces", body: `{"tz":"Europe/Helsinki"}`, tz: "Europe/Helsinki", filters: 1, rangeTo: from},
		{name: "filters are ignored", body: `{"filters":[]}`, tz: "UTC", filters: 1, rangeTo: from},
		{name: "other fields ignored", body: `{"api":"other","measure":{"op":"sum"}}`, tz: "UTC", filters: 1, rangeTo: from},
		{name: "null range removes it", body: `{"range":null}`, tz: "UTC", filters: 1, rangeNil: true},
		{name: "range replaces", body: `{"range":{"field":"$received","from":"2026-06-01T00:00:00Z","to":null}}`,
			tz: "UTC", filters: 1, rangeTo: "2026-06-01T00:00:00Z"},
		{name: "bad range type", body: `{"range":5}`, wantErr: true},
		{name: "not JSON", body: `not json`, wantErr: true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := applyRun(saved, strings.NewReader(c.body))
			if (err != nil) != c.wantErr {
				t.Fatalf("err %v, want error=%v", err, c.wantErr)
			}
			if c.wantErr {
				return
			}
			if got.TZ != c.tz || len(got.Filters) != c.filters {
				t.Fatalf("tz %q filters %d, want %q %d", got.TZ, len(got.Filters), c.tz, c.filters)
			}
			if c.rangeNil {
				if got.Range != nil {
					t.Fatalf("range kept, want removed")
				}
				return
			}
			if got.Range == nil || got.Range.From == nil || *got.Range.From != c.rangeTo {
				t.Fatalf("range %+v, want from %q", got.Range, c.rangeTo)
			}
		})
	}
}

func TestForReportingShowsReleasedReportableFieldsOnly(t *testing.T) {
	released := []schema.Field{{Name: "orderId", Reportable: true}, {Name: "mail", Reportable: false}}
	got := forReporting(apiInfo{Slug: "sales", Name: "Sales", Fields: []schema.Field{{Name: "draftOnly", Reportable: true}},
		SchemaVersion: 2, ReleasedFields: released, UnreleasedChanges: true})
	if len(got.Fields) != 1 || got.Fields[0].Name != "orderId" || got.UnreleasedChanges {
		t.Fatalf("got %+v", got)
	}
	if len(got.ReleasedFields) != 1 || got.ReleasedFields[0].Name != "orderId" || got.SchemaVersion != 2 {
		t.Fatalf("released %+v", got.ReleasedFields)
	}
}

// loginAs signs a user in through the real login route. It returns the session cookie, or nil when refused.
func loginAs(t *testing.T, s *Server, username, password string) (*http.Cookie, int) {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"username": username, "password": password})
	rec := call(s.Routes(), http.MethodPost, "/api/auth/login", string(body), nil)
	for _, c := range rec.Result().Cookies() {
		if c.Name == sessionCookieName && c.Value != "" {
			return c, rec.Code
		}
	}
	return nil, rec.Code
}

func TestCreateUserValidationAndConflict(t *testing.T) {
	fx := newFixture(t)
	h := fx.s.Routes()
	cases := []struct {
		name string
		body string
		want int
	}{
		{"short username", `{"username":"ab","password":"twelve chars","role":"viewer"}`, http.StatusBadRequest},
		{"space in username", `{"username":"bad name","password":"twelve chars","role":"viewer"}`, http.StatusBadRequest},
		{"short password", `{"username":"new.user","password":"short","role":"viewer"}`, http.StatusBadRequest},
		{"unknown role", `{"username":"new.user","password":"twelve chars","role":"owner"}`, http.StatusBadRequest},
		{"created", `{"username":"new.user","password":"twelve chars","role":"reporter"}`, http.StatusCreated},
		{"duplicate", `{"username":"new.user","password":"twelve chars","role":"viewer"}`, http.StatusConflict},
	}
	for _, c := range cases {
		rec := call(h, http.MethodPost, "/api/users", c.body, fx.cookies[roleAdmin])
		if rec.Code != c.want {
			t.Errorf("%s: got %d, want %d (%s)", c.name, rec.Code, c.want, rec.Body)
		}
		if strings.Contains(rec.Body.String(), "twelve chars") {
			t.Errorf("%s: reply shows the password", c.name)
		}
	}
}

func TestListUsersShowsNoHashes(t *testing.T) {
	fx := newFixture(t)
	req := httptest.NewRequest(http.MethodGet, "/api/users", nil)
	req.Header.Set("Authorization", "Bearer "+testAdminToken)
	rec := serve(fx.s.Routes(), req)
	if rec.Code != http.StatusOK {
		t.Fatalf("got %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "password") || strings.Contains(rec.Body.String(), "not-used") {
		t.Fatalf("list shows password data: %s", rec.Body)
	}
	if !strings.Contains(rec.Body.String(), `"role":"reporter"`) {
		t.Fatalf("list lacks roles: %s", rec.Body)
	}
}

func TestLastAdministratorIsKept(t *testing.T) {
	fx := newFixture(t)
	ctx := context.Background()
	second, err := fx.store.CreateUser(ctx, "second.admin", "", "not-used", roleAdmin)
	if err != nil {
		t.Fatal(err)
	}
	admin, _, _ := fx.store.UserByName(ctx, testAdminUser)
	h := fx.s.Routes()
	bearer := func(method, path, body string) int {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+testAdminToken)
		req.Header.Set("Content-Type", "application/json")
		return serve(h, req).Code
	}
	if code := bearer(http.MethodDelete, "/api/users/"+itoa(admin.ID), ""); code != http.StatusNoContent {
		t.Fatalf("delete admin while another admin exists: got %d, want 204", code)
	}
	if code := bearer(http.MethodPut, "/api/users/"+itoa(second.ID), `{"role":"viewer"}`); code != http.StatusConflict {
		t.Fatalf("demote the last admin: got %d, want 409", code)
	}
	if code := bearer(http.MethodDelete, "/api/users/"+itoa(second.ID), ""); code != http.StatusConflict {
		t.Fatalf("delete the last admin: got %d, want 409", code)
	}
}

func TestCannotDeleteOwnAccount(t *testing.T) {
	fx := newFixture(t)
	ctx := context.Background()
	if _, err := fx.store.CreateUser(ctx, "second.admin", "", "not-used", roleAdmin); err != nil {
		t.Fatal(err)
	}
	admin, _, _ := fx.store.UserByName(ctx, testAdminUser)
	rec := call(fx.s.Routes(), http.MethodDelete, "/api/users/"+itoa(admin.ID), "", fx.cookies[roleAdmin])
	if rec.Code != http.StatusConflict {
		t.Fatalf("delete self: got %d, want 409", rec.Code)
	}
}

func TestRoleChangeEndsSessions(t *testing.T) {
	fx := newFixture(t)
	ctx := context.Background()
	viewer, _, _ := fx.store.UserByName(ctx, "viewer-user")
	h := fx.s.Routes()
	req := httptest.NewRequest(http.MethodPut, "/api/users/"+itoa(viewer.ID), strings.NewReader(`{"role":"reporter"}`))
	req.Header.Set("Authorization", "Bearer "+testAdminToken)
	if rec := serve(h, req); rec.Code != http.StatusOK {
		t.Fatalf("change role: got %d (%s)", rec.Code, rec.Body)
	}
	if rec := call(h, http.MethodGet, "/api/auth/me", "", fx.cookies[roleViewer]); rec.Code != http.StatusUnauthorized {
		t.Fatalf("old session after role change: got %d, want 401", rec.Code)
	}
}

func TestPasswordChange(t *testing.T) {
	fx := newFixture(t)
	ctx := context.Background()
	const oldPw, newPw = "old password 1234", "new password 5678"
	if _, err := fx.store.CreateUser(ctx, "pw.user", "", minHash(t, oldPw), roleReporter); err != nil {
		t.Fatal(err)
	}
	h := fx.s.Routes()
	first, code := loginAs(t, fx.s, "pw.user", oldPw)
	if code != http.StatusOK || first == nil {
		t.Fatalf("first sign-in: got %d", code)
	}
	second, _ := loginAs(t, fx.s, "pw.user", oldPw)
	change := func(cookie *http.Cookie, current, next string) int {
		body, _ := json.Marshal(map[string]string{"currentPassword": current, "newPassword": next})
		return call(h, http.MethodPost, "/api/auth/password", string(body), cookie).Code
	}
	if code := change(first, oldPw, "too short"); code != http.StatusBadRequest {
		t.Fatalf("short new password: got %d, want 400", code)
	}
	if code := change(first, "wrong", newPw); code != http.StatusBadRequest {
		t.Fatalf("wrong current password: got %d, want 400", code)
	}
	if code := change(first, oldPw, newPw); code != http.StatusNoContent {
		t.Fatalf("change: got %d, want 204", code)
	}
	if rec := call(h, http.MethodGet, "/api/auth/me", "", first); rec.Code != http.StatusOK {
		t.Fatalf("own session after change: got %d, want 200", rec.Code)
	}
	if rec := call(h, http.MethodGet, "/api/auth/me", "", second); rec.Code != http.StatusUnauthorized {
		t.Fatalf("other session after change: got %d, want 401", rec.Code)
	}
	if _, code := loginAs(t, fx.s, "pw.user", oldPw); code != http.StatusUnauthorized {
		t.Fatalf("old password after change: got %d, want 401", code)
	}
	if _, code := loginAs(t, fx.s, "pw.user", newPw); code != http.StatusOK {
		t.Fatalf("new password after change: got %d, want 200", code)
	}
}

func TestPasswordChangeNeedsSessionNotToken(t *testing.T) {
	fx := newFixture(t)
	req := httptest.NewRequest(http.MethodPost, "/api/auth/password",
		strings.NewReader(`{"currentPassword":"x","newPassword":"twelve chars"}`))
	req.Header.Set("X-Nordveil", "1")
	req.Header.Set("Authorization", "Bearer "+testAdminToken)
	if rec := serve(fx.s.Routes(), req); rec.Code != http.StatusUnauthorized {
		t.Fatalf("admin token on password change: got %d, want 401", rec.Code)
	}
}

func TestWrongCurrentPasswordCountsTowardRateLimit(t *testing.T) {
	fx := newFixture(t)
	ctx := context.Background()
	const pw = "rate limit pw 1234"
	if _, err := fx.store.CreateUser(ctx, "limited.user", "", minHash(t, pw), roleViewer); err != nil {
		t.Fatal(err)
	}
	cookie, _ := loginAs(t, fx.s, "limited.user", pw)
	h := fx.s.Routes()
	bad := `{"currentPassword":"wrong","newPassword":"twelve chars"}`
	for i := 1; i <= maxFailures; i++ {
		if rec := call(h, http.MethodPost, "/api/auth/password", bad, cookie); rec.Code != http.StatusBadRequest {
			t.Fatalf("attempt %d: got %d, want 400", i, rec.Code)
		}
	}
	good := `{"currentPassword":"` + pw + `","newPassword":"twelve chars"}`
	if rec := call(h, http.MethodPost, "/api/auth/password", good, cookie); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("correct password while blocked: got %d, want 429", rec.Code)
	}
}

// itoa writes an id for a path.
func itoa(id int64) string {
	return strconv.FormatInt(id, 10)
}
