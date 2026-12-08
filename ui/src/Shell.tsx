import { Fragment, useState, type ReactNode } from "react";
import { api, errorText, type Account } from "./api";
import { ChangePassword } from "./ChangePassword";
import { ErrorText } from "./common";
import { isAdmin } from "./session";

export type Section = "dashboards" | "reports" | "apis" | "anon" | "dq" | "users" | "settings";

// Shell is the signed-in frame: sidebar with the navigation for the role and the account, and the page.
// section is the current part of the navigation.
export function Shell({
  account,
  section,
  onSignedOut,
  children,
}: {
  account: Account;
  section: Section;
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

  // Admins see everything; reporters and viewers see dashboards and reports only.
  const items: { section: Section; href: string; label: string; group?: string }[] = [
    { section: "dashboards", href: "#/dashboards", label: "Dashboards" },
    { section: "reports", href: "#/reports", label: "Reports" },
    ...(isAdmin(account.role)
      ? [
          { section: "apis" as const, href: "#/apis", label: "APIs" },
          { section: "anon" as const, href: "#/anon", label: "Anonymization" },
          { section: "dq" as const, href: "#/dq", label: "Data quality" },
          { section: "users" as const, href: "#/users", label: "Users", group: "Platform" },
          { section: "settings" as const, href: "#/settings", label: "Settings" },
        ]
      : []),
  ];

  return (
    <div className="shell">
      <aside className="side">
        <a className="brand" href="#/dashboards">
          <img src="/favicon.svg" alt="" />
          Nordveil
        </a>
        <nav className="nav">
          {items.map((item) => (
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
        <div className="side-foot">
          <span>{account.username}</span>
          <span className="hint">{ROLE_NAME[account.role]}</span>
          <ChangePassword />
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

const ROLE_NAME: Record<Account["role"], string> = { admin: "Admin", reporter: "Reporter", viewer: "Viewer" };
