import { useEffect, useRef, useState } from "react";
import { api, displayNameOf, errorText, initialsOf, type Account } from "./api";
import { ErrorText } from "./common";
import { isAdmin } from "./session";

const ROLE_NAME: Record<Account["role"], string> = { admin: "Admin", reporter: "Reporter", viewer: "Viewer" };

// UserMenu is the top-right profile pill dropdown with account actions and mode switching for admins.
export function UserMenu({
  account,
  mode,
  onSignedOut,
}: {
  account: Account;
  mode: "user" | "admin";
  onSignedOut: () => void;
}) {
  const detailsRef = useRef<HTMLDetailsElement>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  function close() {
    if (detailsRef.current) detailsRef.current.open = false;
  }

  useEffect(() => {
    function onDocClick(e: MouseEvent) {
      if (detailsRef.current?.open && !detailsRef.current.contains(e.target as Node)) {
        detailsRef.current.open = false;
      }
    }
    function onKeyDown(e: KeyboardEvent) {
      if (e.key === "Escape" && detailsRef.current?.open) {
        detailsRef.current.open = false;
      }
    }
    function onHashChange() {
      close();
    }
    document.addEventListener("click", onDocClick);
    document.addEventListener("keydown", onKeyDown);
    window.addEventListener("hashchange", onHashChange);
    return () => {
      document.removeEventListener("click", onDocClick);
      document.removeEventListener("keydown", onKeyDown);
      window.removeEventListener("hashchange", onHashChange);
    };
  }, []);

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

  const label = displayNameOf(account);
  const initial = initialsOf(account);

  return (
    <details className="user-menu" ref={detailsRef}>
      <summary className="user-menu-trigger">
        <span className="user-avatar" aria-hidden="true">
          {initial}
        </span>
        <span className="user-name">{label}</span>
        <span className="user-chevron" aria-hidden="true">
          ▾
        </span>
      </summary>
      <div className="user-menu-panel" role="menu">
        <div className="user-menu-head">
          <strong>{label}</strong>
          <span className="badge draft">{ROLE_NAME[account.role]}</span>
        </div>
        <a href="#/profile" role="menuitem" onClick={close}>
          Profile
        </a>
        <a href="#/account/password" role="menuitem" onClick={close}>
          Change password
        </a>
        {isAdmin(account.role) && (
          <>
            <hr className="menu-sep" />
            {mode === "user" ? (
              <a href="#/apis" role="menuitem" onClick={close}>
                Administration
              </a>
            ) : (
              <a href="#/dashboards" role="menuitem" onClick={close}>
                Reporting
              </a>
            )}
          </>
        )}
        <hr className="menu-sep" />
        <button type="button" className="user-menu-signout" role="menuitem" onClick={() => void signOut()} disabled={busy}>
          Sign out
        </button>
        {error && (
          <div className="user-menu-error">
            <ErrorText message={error} />
          </div>
        )}
      </div>
    </details>
  );
}
