import { StrictMode, useEffect, useState } from "react";
import { createRoot } from "react-dom/client";
import { api, setUnauthorizedHandler } from "./api";
import { ApiBuilder, ApiEdit } from "./ApiBuilder";
import { ApiDetail } from "./ApiDetail";
import { ApisPage } from "./ApisPage";
import { DashboardEditor } from "./DashboardEditor";
import { DashboardsPage } from "./DashboardsPage";
import { DashboardView } from "./DashboardView";
import { Login } from "./Login";
import { ReportEditor } from "./ReportEditor";
import { ReportsPage } from "./ReportsPage";
import { Shell } from "./Shell";
import "./styles.css";

type Auth = { status: "loading" } | { status: "out" } | { status: "in"; username: string };

type Route =
  | { page: "dashboards" }
  | { page: "dashboard-new" }
  | { page: "dashboard"; id: number }
  | { page: "dashboard-edit"; id: number }
  | { page: "list" }
  | { page: "new" }
  | { page: "edit"; slug: string }
  | { page: "detail"; slug: string }
  | { page: "reports" }
  | { page: "report-new" }
  | { page: "report"; id: number };

function safeDecode(text: string): string {
  try {
    return decodeURIComponent(text);
  } catch {
    return text;
  }
}

// parseRoute reads #/dashboards, #/dashboards/new, #/dashboards/{id}/edit and #/dashboards/{id}, #/apis,
// #/apis/new, #/apis/{slug}/edit and #/apis/{slug}, and #/reports, #/reports/new and #/reports/{id}.
// Any other hash shows the dashboards, the first page.
export function parseRoute(hash: string): Route {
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
    if (/^\d+$/.test(r[1])) return { page: "report", id: Number(r[1]) };
    return { page: "reports" };
  }
  const m = /^#\/apis(?:\/(.+))?$/.exec(hash);
  if (!m) return { page: "dashboards" };
  if (m[1] === undefined) return { page: "list" };
  if (m[1] === "new") return { page: "new" };
  const edit = /^(.+)\/edit$/.exec(m[1]);
  if (edit) return { page: "edit", slug: safeDecode(edit[1]) };
  return { page: "detail", slug: safeDecode(m[1]) };
}

// sectionOf is the navigation item a route belongs to.
function sectionOf(route: Route): "dashboards" | "apis" | "reports" {
  if (route.page.startsWith("dashboard")) return "dashboards";
  if (route.page === "reports" || route.page.startsWith("report")) return "reports";
  return "apis";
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
      (me) => {
        if (current) setAuth({ status: "in", username: me.username });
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
    return <Login onSignedIn={(username) => setAuth({ status: "in", username })} />;
  }
  return (
    <Shell
      username={auth.username}
      section={sectionOf(route)}
      onSignedOut={() => setAuth({ status: "out" })}
    >
      {route.page === "dashboards" && <DashboardsPage />}
      {route.page === "dashboard-new" && <DashboardEditor key="new" id={null} />}
      {route.page === "dashboard" && <DashboardView key={route.id} id={route.id} />}
      {route.page === "dashboard-edit" && <DashboardEditor key={`edit-${route.id}`} id={route.id} />}
      {route.page === "list" && <ApisPage />}
      {route.page === "new" && <ApiBuilder />}
      {route.page === "edit" && <ApiEdit key={route.slug} slug={route.slug} />}
      {route.page === "detail" && <ApiDetail key={route.slug} slug={route.slug} />}
      {route.page === "reports" && <ReportsPage />}
      {route.page === "report-new" && <ReportEditor key="new" id={null} />}
      {route.page === "report" && <ReportEditor key={route.id} id={route.id} />}
    </Shell>
  );
}

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <App />
  </StrictMode>,
);
