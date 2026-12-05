import { useState, type FormEvent } from "react";
import { api, errorText, type Account } from "./api";
import { ErrorText } from "./common";

// Login asks for the username and password of a user. Nothing is stored: the session is a cookie.
export function Login({ onSignedIn }: { onSignedIn: (account: Account) => void }) {
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  async function submit(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError("");
    try {
      const account = await api.login(username.trim(), password);
      setPassword("");
      onSignedIn(account);
    } catch (err) {
      setError(errorText(err));
      setBusy(false);
    }
  }

  return (
    <main className="login">
      <form className="login-card" onSubmit={submit}>
        <div className="brand">
          <img src="/favicon.svg" alt="" />
          Nordveil
        </div>
        <h1>Sign in</h1>
        <label className="field">
          <span>Username</span>
          <input autoComplete="username" required value={username} onChange={(e) => setUsername(e.target.value)} />
        </label>
        <label className="field">
          <span>Password</span>
          <input
            type="password"
            autoComplete="current-password"
            required
            value={password}
            onChange={(e) => setPassword(e.target.value)}
          />
        </label>
        <ErrorText message={error} />
        <button className="btn" type="submit" disabled={busy}>
          Sign in
        </button>
      </form>
    </main>
  );
}
