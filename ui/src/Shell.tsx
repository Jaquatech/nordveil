import { Fragment, type ReactNode } from "react";
import type { Account } from "./api";
import { UserMenu } from "./UserMenu";
import { UserSidebar } from "./UserSidebar";

export type Section =
  | "dashboards"
  | "reports"
  | "anon-reports"
  | "dq-reports"
  | "profile"
  | "apis"
  | "anon"
  | "dq"
  | "users"
  | "settings"
  | "docs";

// Shell is the signed-in frame: separate user (reporting) sidebar vs admin sidebar, plus topbar with profile menu.
export function Shell({
  account,
  mode,
  section,
  activeHref,
  onSignedOut,
  children,
}: {
  account: Account;
  mode: "user" | "admin";
  section: Section;
  activeHref: string;
  onSignedOut: () => void;
  children: ReactNode;
}) {
  const adminItems: { section: Section; href: string; label: string; group?: string }[] = [
    { section: "apis", href: "#/apis", label: "APIs" },
    { section: "anon", href: "#/anon", label: "Anonymization" },
    { section: "dq", href: "#/dq", label: "Data quality" },
    { section: "users", href: "#/users", label: "Users", group: "Platform" },
    { section: "settings", href: "#/settings", label: "Settings" },
    { section: "docs", href: "#/docs", label: "Docs" },
  ];

  return (
    <div className="shell">
      <aside className={mode === "admin" ? "side side-admin" : "side"}>
        <a className="brand" href={mode === "admin" ? "#/apis" : "#/dashboards"}>
          <img src="/favicon.svg" alt="" />
          <span>Nordveil</span>
          {mode === "admin" && <span className="badge draft brand-badge">Admin</span>}
        </a>

        {mode === "admin" ? (
          <nav className="nav" aria-label="Administration navigation">
            <a href="#/dashboards" className="back-link">
              ← Back to reporting
            </a>
            {adminItems.map((item) => (
              <Fragment key={item.section}>
                {item.group && <span className="nav-group">{item.group}</span>}
                <a
                  href={item.href}
                  className={section === item.section ? "on" : undefined}
                  aria-current={section === item.section ? "page" : undefined}
                >
                  {item.label}
                </a>
              </Fragment>
            ))}
          </nav>
        ) : (
          <UserSidebar activeHref={activeHref} section={section} />
        )}
      </aside>
      <div className="shell-body">
        <header className="topbar">
          <div className="topbar-left">
            {mode === "admin" && <span className="badge">Administration</span>}
          </div>
          <UserMenu account={account} mode={mode} onSignedOut={onSignedOut} />
        </header>
        <main className="main">{children}</main>
      </div>
    </div>
  );
}
