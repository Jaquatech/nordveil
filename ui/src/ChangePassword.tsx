import { useState, type FormEvent } from "react";
import { api, errorText } from "./api";
import { ErrorText } from "./common";

// ChangePassword changes the signed-in user's own password. Core ends the user's other sessions; this one stays.
// The passwords are kept in form state only.
export function ChangePassword() {
  const [open, setOpen] = useState(false);
  const [current, setCurrent] = useState("");
  const [next, setNext] = useState("");
  const [repeat, setRepeat] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [done, setDone] = useState(false);

  function close() {
    setOpen(false);
    setCurrent("");
    setNext("");
    setRepeat("");
    setError("");
    setDone(false);
  }

  async function submit(e: FormEvent) {
    e.preventDefault();
    if (next !== repeat) {
      setError("The new passwords do not match.");
      return;
    }
    setBusy(true);
    setError("");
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

  if (!open) {
    return (
      <button className="btn quiet small" onClick={() => setOpen(true)}>
        Change password
      </button>
    );
  }

  if (done) {
    return (
      <div className="pw-form">
        <p className="hint">Password changed. Your other sessions were signed out.</p>
        <button className="btn quiet small" onClick={close}>
          Close
        </button>
      </div>
    );
  }

  return (
    <form className="pw-form" onSubmit={submit}>
      <label className="field">
        <span>Current password</span>
        <input type="password" autoComplete="current-password" required value={current} onChange={(e) => setCurrent(e.target.value)} />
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
        <button className="btn small" type="submit" disabled={busy}>
          Save
        </button>
        <button className="btn quiet small" type="button" disabled={busy} onClick={close}>
          Cancel
        </button>
      </div>
    </form>
  );
}
