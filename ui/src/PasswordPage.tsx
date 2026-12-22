import { useState, type FormEvent } from "react";
import { api, errorText } from "./api";
import { ErrorText } from "./common";

// PasswordPage lets the signed-in user change their own password.
export function PasswordPage() {
  const [current, setCurrent] = useState("");
  const [next, setNext] = useState("");
  const [repeat, setRepeat] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [done, setDone] = useState(false);

  async function submit(e: FormEvent) {
    e.preventDefault();
    if (next !== repeat) {
      setError("The new passwords do not match.");
      return;
    }
    setBusy(true);
    setError("");
    setDone(false);
    try {
      await api.changePassword(current, next);
      setCurrent("");
      setNext("");
      setRepeat("");
      setDone(true);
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
          <h1>Change password</h1>
          <p className="sub">Your other sessions will be signed out after saving.</p>
        </div>
        <div className="actions">
          <a className="btn quiet small" href="#/profile">
            Back to profile
          </a>
        </div>
      </header>
      <section className="panel">
        {done && <p className="badge live">Password changed. Your other sessions were signed out.</p>}
        <form className="stack" style={{ maxWidth: 420 }} onSubmit={(e) => void submit(e)}>
          <label className="field">
            <span>Current password</span>
            <input
              type="password"
              autoComplete="current-password"
              required
              value={current}
              onChange={(e) => setCurrent(e.target.value)}
            />
          </label>
          <label className="field">
            <span>New password</span>
            <input
              type="password"
              autoComplete="new-password"
              required
              minLength={12}
              value={next}
              onChange={(e) => setNext(e.target.value)}
            />
          </label>
          <label className="field">
            <span>Repeat new password</span>
            <input
              type="password"
              autoComplete="new-password"
              required
              minLength={12}
              value={repeat}
              onChange={(e) => setRepeat(e.target.value)}
            />
          </label>
          <ErrorText message={error} />
          <div className="actions">
            <button className="btn" type="submit" disabled={busy}>
              Save password
            </button>
          </div>
        </form>
      </section>
    </>
  );
}
