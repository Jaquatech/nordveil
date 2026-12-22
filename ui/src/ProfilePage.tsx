import { useState, type FormEvent } from "react";
import { api, errorText, type Account } from "./api";
import { ErrorText } from "./common";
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

// ProfilePage displays the signed-in user's account summary and lets them edit their display name.
export function ProfilePage({
  account,
  onAccountUpdated,
}: {
  account: Account;
  onAccountUpdated: (next: Account) => void;
}) {
  const info = ROLE_INFO[account.role];
  const [name, setName] = useState(account.name ?? "");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [saved, setSaved] = useState(false);

  async function submit(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError("");
    setSaved(false);
    try {
      const updated = await api.updateProfile(name.trim());
      setName(updated.name ?? "");
      onAccountUpdated(updated);
      setSaved(true);
    } catch (err) {
      setError(errorText(err));
    } finally {
      setBusy(false);
    }
  }

  return (
    <>
      <header className="page-head">
        <div>
          <h1>Profile</h1>
          <p className="sub">Your account and permissions in Nordveil.</p>
        </div>
      </header>
      <section className="panel">
        <form className="stack" style={{ maxWidth: 420 }} onSubmit={(e) => void submit(e)}>
          <label className="field">
            <span>Name</span>
            <input
              maxLength={100}
              placeholder="Your display name"
              value={name}
              onChange={(e) => {
                setName(e.target.value);
                setSaved(false);
              }}
            />
          </label>
          <p className="hint">Shown in the top-right menu instead of your username.</p>
          <ErrorText message={error} />
          <div className="actions">
            <button className="btn" type="submit" disabled={busy}>
              Save name
            </button>
            {saved && <span className="badge live">Saved</span>}
          </div>
        </form>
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
