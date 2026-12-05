import { useState, type ReactNode } from "react";
import { api, errorText } from "./api";
import { ErrorText } from "./common";

// Shell is the signed-in frame: sidebar with the navigation and the account, and the page.
// section is the current part of the navigation.
export function Shell({
  username,
  section,
  onSignedOut,
  children,
}: {
  username: string;
  section: "dashboards" | "apis" | "reports";
  onSignedOut: () => void;
  children: ReactNode;
}) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  async function signOut() {
    setBusy(true);
    setError("");
    try {
      await api.logout();
      onSignedOut();
    } catch (err) {
      setError(errorText(err));
      setBusy(false);
    }
  }

  return (
    <div className="shell">
      <aside className="side">
        <a className="brand" href="#/apis">
          <img src="/favicon.svg" alt="" />
          Nordveil
        </a>
        <nav className="nav">
          <a href="#/dashboards" className={section === "dashboards" ? "on" : undefined} aria-current={section === "dashboards" ? "page" : undefined}>
            Dashboards
          </a>
          <a href="#/apis" className={section === "apis" ? "on" : undefined} aria-current={section === "apis" ? "page" : undefined}>
            APIs
          </a>
          <a href="#/reports" className={section === "reports" ? "on" : undefined} aria-current={section === "reports" ? "page" : undefined}>
            Reports
          </a>
        </nav>
        <div className="side-foot">
          <span>{username}</span>
          <button className="btn quiet small" onClick={signOut} disabled={busy}>
            Sign out
          </button>
          <ErrorText message={error} />
        </div>
      </aside>
      <main className="main">{children}</main>
    </div>
  );
}
