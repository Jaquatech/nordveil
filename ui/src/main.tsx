import { StrictMode, useEffect, useState } from "react";
import { createRoot } from "react-dom/client";
import { api, setUnauthorizedHandler, type Account } from "./api";
import { AnonCompare } from "./AnonCompare";
import { AnonEditor } from "./AnonEditor";
import { AnonPage } from "./AnonPage";
import { AnonReportsPage } from "./AnonReportsPage";
import { AnonRules } from "./AnonRules";
import { AnonSaved } from "./AnonSaved";
import { ApiBuilder, ApiEdit } from "./ApiBuilder";
import { ApiDetail } from "./ApiDetail";
import { ApisPage } from "./ApisPage";
import { DashboardEditor } from "./DashboardEditor";
import { DashboardsPage } from "./DashboardsPage";
import { DashboardView } from "./DashboardView";
import { DocsPage, type DocsTab } from "./DocsPage";
import { DqCompare } from "./DqCompare";
import { DqEditor } from "./DqEditor";
import { DqPage } from "./DqPage";
import { DqReportsPage } from "./DqReportsPage";
import { DqSaved } from "./DqSaved";
import { Login } from "./Login";
import { PasswordPage } from "./PasswordPage";
import { ProfilePage } from "./ProfilePage";
import { ReportEditor } from "./ReportEditor";
import { ReportsPage } from "./ReportsPage";
import { ReportView } from "./ReportView";
import { SettingsPage } from "./SettingsPage";
import { Shell, type Section } from "./Shell";
import { canBuild, isAdmin, SessionContext } from "./session";
import { UsersPage } from "./UsersPage";
import "./styles.css";

type Auth = { status: "loading" } | { status: "out" } | { status: "in"; account: Account };

type Route =
  // User / reporting side
  | { page: "dashboards" }
  | { page: "dashboard-new" }
  | { page: "dashboard"; id: number }
  | { page: "dashboard-edit"; id: number }
  | { page: "reports" }
  | { page: "report-new" }
  | { page: "report"; id: number }
  | { page: "report-edit"; id: number }
  | { page: "anon-reports" }
  | { page: "anon-report"; id: number }
  | { page: "anon-report-compare"; a: number; b: number }
  | { page: "dq-reports" }
  | { page: "dq-report"; id: number }
  | { page: "dq-report-compare"; a: number; b: number }
  | { page: "profile" }
  | { page: "password" }
  // Admin side
  | { page: "list" }
  | { page: "new" }
  | { page: "edit"; slug: string }
  | { page: "detail"; slug: string }
  | { page: "users" }
  | { page: "settings" }
  | { page: "docs"; doc: string; tab: DocsTab }
  | { page: "anon" }
  | { page: "anon-new" }
  | { page: "anon-rules" }
  | { page: "anon-template"; id: number }
  | { page: "anon-run"; id: number }
  | { page: "anon-compare"; a: number; b: number }
  | { page: "dq" }
  | { page: "dq-new"; api: string | null }
  | { page: "dq-template"; id: number }
  | { page: "dq-run"; id: number }
  | { page: "dq-compare"; a: number; b: number };

function safeDecode(text: string): string {
  try {
    return decodeURIComponent(text);
  } catch {
    return text;
  }
}

// parseRoute reads user-side reporting routes (#/dashboards*, #/reports*, #/anon-reports*, #/dq-reports*,
// #/profile, #/account/password) and admin-side routes (#/admin, #/apis*, #/anon*, #/dq*, #/users, #/settings).
export function parseRoute(hash: string): Route {
  if (hash === "#/profile") return { page: "profile" };
  if (hash === "#/account/password") return { page: "password" };
  if (hash === "#/admin") return { page: "list" };

  const d = /^#\/dashboards(?:\/(.+))?$/.exec(hash);
  if (d) {
    if (d[1] === undefined) return { page: "dashboards" };
    if (d[1] === "new") return { page: "dashboard-new" };
    const edit = /^(\d+)\/edit$/.exec(d[1]);
    if (edit) return { page: "dashboard-edit", id: Number(edit[1]) };
    if (/^\d+$/.test(d[1])) return { page: "dashboard", id: Number(d[1]) };
    return { page: "dashboards" };
  }
  const r = /^#\/reports(?:\/(.+))?$/.exec(hash);
  if (r) {
    if (r[1] === undefined) return { page: "reports" };
    if (r[1] === "new") return { page: "report-new" };
    const edit = /^(\d+)\/edit$/.exec(r[1]);
    if (edit) return { page: "report-edit", id: Number(edit[1]) };
    if (/^\d+$/.test(r[1])) return { page: "report", id: Number(r[1]) };
    return { page: "reports" };
  }
  const ar = /^#\/anon-reports(?:\/([^?]+))?(?:\?(.*))?$/.exec(hash);
  if (ar) {
    const [, path, query] = ar;
    if (path === undefined) return { page: "anon-reports" };
    if (/^\d+$/.test(path)) return { page: "anon-report", id: Number(path) };
    if (path === "compare") {
      const params = new URLSearchParams(query ?? "");
      const a = Number(params.get("a"));
      const b = Number(params.get("b"));
      if (Number.isInteger(a) && Number.isInteger(b) && a > 0 && b > 0) return { page: "anon-report-compare", a, b };
    }
    return { page: "anon-reports" };
  }
  const dr = /^#\/dq-reports(?:\/([^?]+))?(?:\?(.*))?$/.exec(hash);
  if (dr) {
    const [, path, query] = dr;
    if (path === undefined) return { page: "dq-reports" };
    if (/^\d+$/.test(path)) return { page: "dq-report", id: Number(path) };
    if (path === "compare") {
      const params = new URLSearchParams(query ?? "");
      const a = Number(params.get("a"));
      const b = Number(params.get("b"));
      if (Number.isInteger(a) && Number.isInteger(b) && a > 0 && b > 0) return { page: "dq-report-compare", a, b };
    }
    return { page: "dq-reports" };
  }
  if (hash === "#/users") return { page: "users" };
  if (hash === "#/settings") return { page: "settings" };
  const docMatch = /^#\/docs(?:\/([^?]+))?(?:\?(.*))?$/.exec(hash);
  if (docMatch) {
    const doc = docMatch[1] ? safeDecode(docMatch[1]).toLowerCase() : "readme";
    const params = new URLSearchParams(docMatch[2] ?? "");
    const rawTab = params.get("tab");
    const tab: DocsTab = rawTab === "history" || rawTab === "system" ? rawTab : "docs";
    return { page: "docs", doc, tab };
  }
  const n = /^#\/anon(?:\/([^?]+))?(?:\?(.*))?$/.exec(hash);
  if (n) {
    const [, path, query] = n;
    if (path === undefined) return { page: "anon" };
    if (path === "new") return { page: "anon-new" };
    if (path === "rules") return { page: "anon-rules" };
    const tpl = /^templates\/(\d+)$/.exec(path);
    if (tpl) return { page: "anon-template", id: Number(tpl[1]) };
    const run = /^runs\/(\d+)$/.exec(path);
    if (run) return { page: "anon-run", id: Number(run[1]) };
    if (path === "compare") {
      const params = new URLSearchParams(query ?? "");
      const a = Number(params.get("a"));
      const b = Number(params.get("b"));
      if (Number.isInteger(a) && Number.isInteger(b) && a > 0 && b > 0) return { page: "anon-compare", a, b };
    }
    return { page: "anon" };
  }
  const q = /^#\/dq(?:\/([^?]+))?(?:\?(.*))?$/.exec(hash);
  if (q) {
    const [, path, query] = q;
    const params = new URLSearchParams(query ?? "");
    if (path === undefined) return { page: "dq" };
    if (path === "new") return { page: "dq-new", api: params.get("api") };
    const tpl = /^templates\/(\d+)$/.exec(path);
    if (tpl) return { page: "dq-template", id: Number(tpl[1]) };
    const run = /^runs\/(\d+)$/.exec(path);
    if (run) return { page: "dq-run", id: Number(run[1]) };
    if (path === "compare") {
      const a = Number(params.get("a"));
      const b = Number(params.get("b"));
      if (Number.isInteger(a) && Number.isInteger(b) && a > 0 && b > 0) return { page: "dq-compare", a, b };
    }
    return { page: "dq" };
  }
  const m = /^#\/apis(?:\/(.+))?$/.exec(hash);
  if (!m) return { page: "dashboards" };
  if (m[1] === undefined) return { page: "list" };
  if (m[1] === "new") return { page: "new" };
  const edit = /^(.+)\/edit$/.exec(m[1]);
  if (edit) return { page: "edit", slug: safeDecode(edit[1]) };
  return { page: "detail", slug: safeDecode(m[1]) };
}

function modeOf(route: Route): "user" | "admin" {
  switch (route.page) {
    case "list":
    case "new":
    case "edit":
    case "detail":
    case "users":
    case "settings":
    case "docs":
    case "anon":
    case "anon-new":
    case "anon-rules":
    case "anon-template":
    case "anon-run":
    case "anon-compare":
    case "dq":
    case "dq-new":
    case "dq-template":
    case "dq-run":
    case "dq-compare":
      return "admin";
    default:
      return "user";
  }
}

// sectionOf is the navigation item a route belongs to.
function sectionOf(route: Route): Section {
  if (route.page.startsWith("dashboard")) return "dashboards";
  if (route.page === "reports" || route.page.startsWith("report")) return "reports";
  if (route.page.startsWith("anon-report")) return "anon-reports";
  if (route.page.startsWith("dq-report")) return "dq-reports";
  if (route.page === "profile" || route.page === "password") return "profile";
  if (route.page === "users") return "users";
  if (route.page === "settings") return "settings";
  if (route.page === "docs") return "docs";
  if (route.page.startsWith("anon")) return "anon";
  if (route.page === "dq" || route.page.startsWith("dq-")) return "dq";
  return "apis";
}

function activeHrefOf(route: Route): string {
  switch (route.page) {
    case "dashboards":
      return "#/dashboards";
    case "dashboard":
    case "dashboard-edit":
      return `#/dashboards/${route.id}`;
    case "reports":
      return "#/reports";
    case "report":
    case "report-edit":
      return `#/reports/${route.id}`;
    case "anon-reports":
    case "anon-report-compare":
      return "#/anon-reports";
    case "anon-report":
      return `#/anon-reports/${route.id}`;
    case "dq-reports":
    case "dq-report-compare":
      return "#/dq-reports";
    case "dq-report":
      return `#/dq-reports/${route.id}`;
    default:
      return "";
  }
}

// allowed reports whether a role may use a route. A route the role may not use shows the dashboards instead.
// The screens and the core both check this; the core is the one that counts.
function allowed(route: Route, role: Account["role"]): boolean {
  switch (route.page) {
    case "dashboard-new":
    case "dashboard-edit":
    case "report-new":
    case "report-edit":
      return canBuild(role);
    case "list":
    case "new":
    case "edit":
    case "detail":
    case "users":
    case "settings":
    case "docs":
    case "dq":
    case "dq-new":
    case "dq-template":
    case "dq-run":
    case "dq-compare":
    case "anon":
    case "anon-new":
    case "anon-rules":
    case "anon-template":
    case "anon-run":
    case "anon-compare":
      return isAdmin(role);
    default:
      return true;
  }
}

function useRoute(): Route {
  const [hash, setHash] = useState(window.location.hash);
  useEffect(() => {
    const onChange = () => setHash(window.location.hash);
    window.addEventListener("hashchange", onChange);
    return () => window.removeEventListener("hashchange", onChange);
  }, []);
  return parseRoute(hash);
}

function App() {
  const [auth, setAuth] = useState<Auth>({ status: "loading" });
  const route = useRoute();

  useEffect(() => {
    setUnauthorizedHandler(() => setAuth({ status: "out" }));
    return () => setUnauthorizedHandler(null);
  }, []);

  useEffect(() => {
    let current = true;
    api.me().then(
      (account) => {
        if (current) setAuth({ status: "in", account });
      },
      () => {
        if (current) setAuth({ status: "out" });
      },
    );
    return () => {
      current = false;
    };
  }, []);

  if (auth.status === "loading") {
    return (
      <main className="login">
        <p className="sub">Loading…</p>
      </main>
    );
  }
  if (auth.status === "out") {
    return (
      <Login
        onSignedIn={(account) => {
          window.location.hash = "#/dashboards";
          setAuth({ status: "in", account });
        }}
      />
    );
  }

  const account = auth.account;
  const shown: Route = allowed(route, account.role) ? route : { page: "dashboards" };
  return (
    <SessionContext.Provider value={account}>
      <Shell
        account={account}
        mode={modeOf(shown)}
        section={sectionOf(shown)}
        activeHref={activeHrefOf(shown)}
        onSignedOut={() => setAuth({ status: "out" })}
      >
        {shown.page === "dashboards" && <DashboardsPage />}
        {shown.page === "dashboard-new" && <DashboardEditor key="new" id={null} />}
        {shown.page === "dashboard" && <DashboardView key={shown.id} id={shown.id} />}
        {shown.page === "dashboard-edit" && <DashboardEditor key={`edit-${shown.id}`} id={shown.id} />}
        {shown.page === "reports" && <ReportsPage />}
        {shown.page === "report-new" && <ReportEditor key="new" id={null} />}
        {shown.page === "report" && <ReportView key={shown.id} id={shown.id} />}
        {shown.page === "report-edit" && <ReportEditor key={`edit-${shown.id}`} id={shown.id} />}
        {shown.page === "anon-reports" && <AnonReportsPage />}
        {shown.page === "anon-report" && <AnonSaved key={`ur-${shown.id}`} id={shown.id} userSide />}
        {shown.page === "anon-report-compare" && (
          <AnonCompare key={`uc-${shown.a}-${shown.b}`} a={shown.a} b={shown.b} backHref="#/anon-reports" />
        )}
        {shown.page === "dq-reports" && <DqReportsPage />}
        {shown.page === "dq-report" && <DqSaved key={`udr-${shown.id}`} id={shown.id} userSide />}
        {shown.page === "dq-report-compare" && (
          <DqCompare key={`udc-${shown.a}-${shown.b}`} a={shown.a} b={shown.b} backHref="#/dq-reports" />
        )}
        {shown.page === "profile" && (
          <ProfilePage
            account={account}
            onAccountUpdated={(next) => setAuth({ status: "in", account: next })}
          />
        )}
        {shown.page === "password" && <PasswordPage />}
        {shown.page === "list" && <ApisPage />}
        {shown.page === "new" && <ApiBuilder />}
        {shown.page === "edit" && <ApiEdit key={shown.slug} slug={shown.slug} />}
        {shown.page === "detail" && <ApiDetail key={shown.slug} slug={shown.slug} />}
        {shown.page === "users" && (
          <UsersPage onAccountUpdated={(next) => setAuth({ status: "in", account: next })} />
        )}
        {shown.page === "settings" && <SettingsPage />}
        {shown.page === "docs" && <DocsPage doc={shown.doc} tab={shown.tab} />}
        {shown.page === "anon" && <AnonPage />}
        {shown.page === "anon-new" && <AnonEditor key="new" templateId={null} />}
        {shown.page === "anon-rules" && <AnonRules />}
        {shown.page === "anon-template" && <AnonEditor key={`t${shown.id}`} templateId={shown.id} />}
        {shown.page === "anon-run" && <AnonSaved key={`ar-${shown.id}`} id={shown.id} />}
        {shown.page === "anon-compare" && <AnonCompare key={`${shown.a}-${shown.b}`} a={shown.a} b={shown.b} />}
        {shown.page === "dq" && <DqPage />}
        {shown.page === "dq-new" && <DqEditor key={`new-${shown.api ?? ""}`} templateId={null} initialApi={shown.api} />}
        {shown.page === "dq-template" && <DqEditor key={`t${shown.id}`} templateId={shown.id} initialApi={null} />}
        {shown.page === "dq-run" && <DqSaved key={`adr-${shown.id}`} id={shown.id} />}
        {shown.page === "dq-compare" && <DqCompare key={`${shown.a}-${shown.b}`} a={shown.a} b={shown.b} />}
      </Shell>
    </SessionContext.Provider>
  );
}

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <App />
  </StrictMode>,
);
