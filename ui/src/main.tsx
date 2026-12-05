import { StrictMode, useEffect, useState } from "react";
import { createRoot } from "react-dom/client";
import { api, setUnauthorizedHandler } from "./api";
import { ApiBuilder, ApiEdit } from "./ApiBuilder";
import { ApiDetail } from "./ApiDetail";
import { ApisPage } from "./ApisPage";
import { Login } from "./Login";
import { Shell } from "./Shell";
import "./styles.css";

type Auth = { status: "loading" } | { status: "out" } | { status: "in"; username: string };

type Route =
  | { page: "list" }
  | { page: "new" }
  | { page: "edit"; slug: string }
  | { page: "detail"; slug: string };

function safeDecode(text: string): string {
  try {
    return decodeURIComponent(text);
  } catch {
    return text;
  }
}

// parseRoute reads #/apis, #/apis/new, #/apis/{slug}/edit and #/apis/{slug}. Any other hash shows the list.
export function parseRoute(hash: string): Route {
  const m = /^#\/apis(?:\/(.+))?$/.exec(hash);
  if (!m || m[1] === undefined) return { page: "list" };
  if (m[1] === "new") return { page: "new" };
  const edit = /^(.+)\/edit$/.exec(m[1]);
  if (edit) return { page: "edit", slug: safeDecode(edit[1]) };
  return { page: "detail", slug: safeDecode(m[1]) };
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
    <Shell username={auth.username} onSignedOut={() => setAuth({ status: "out" })}>
      {route.page === "list" && <ApisPage />}
      {route.page === "new" && <ApiBuilder />}
      {route.page === "edit" && <ApiEdit key={route.slug} slug={route.slug} />}
      {route.page === "detail" && <ApiDetail key={route.slug} slug={route.slug} />}
    </Shell>
  );
}

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <App />
  </StrictMode>,
);
