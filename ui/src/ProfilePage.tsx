import type { Account } from "./api";
import { isAdmin } from "./session";

const ROLE_INFO: Record<Account["role"], { label: string; summary: string }> = {
  admin: {
    label: "Admin",
    summary: "Full access to reporting, dashboards, APIs, checks, users, and environment settings.",
  },
  reporter: {
    label: "Reporter",
    summary: "Can view and create dashboards and reports, and view saved anonymization and data quality results.",
  },
  viewer: {
    label: "Viewer",
    summary: "Read-only access to dashboards, saved reports, and saved anonymization and data quality results.",
  },
};

// ProfilePage displays the signed-in user's account summary and shortcuts.
export function ProfilePage({ account }: { account: Account }) {
  const info = ROLE_INFO[account.role];
  return (
    <>
      <header className="page-head">
        <div>
          <h1>Profile</h1>
          <p className="sub">Your account and permissions in Nordveil.</p>
        </div>
      </header>
      <section className="panel">
        <div className="stack">
          <div className="field">
            <span>Username</span>
            <strong>{account.username}</strong>
          </div>
          <div className="field">
            <span>Role</span>
            <div>
              <span className="badge">{info.label}</span>
            </div>
            <p className="hint">{info.summary}</p>
          </div>
          <div className="actions">
            <a className="btn quiet" href="#/account/password">
              Change password
            </a>
            {isAdmin(account.role) && (
              <a className="btn" href="#/apis">
                Open Administration
              </a>
            )}
          </div>
        </div>
      </section>
    </>
  );
}
