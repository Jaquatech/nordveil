import { useEffect, useState, type FormEvent } from "react";
import { api, errorText, type Account, type Role, type UserRow } from "./api";
import { ErrorText } from "./common";
import { formatReceived } from "./format";
import { useSession } from "./session";

const ROLES: Role[] = ["admin", "reporter", "viewer"];

const ROLE_LABEL: Record<Role, string> = { admin: "Admin", reporter: "Reporter", viewer: "Viewer" };

// UsersPage lists the users and lets an administrator add them, change their role or password, and delete them.
// Passwords exist only in the form state while they are typed. Core refuses what would leave no administrator.
export function UsersPage({ onAccountUpdated }: { onAccountUpdated?: (next: Account) => void }) {
  const me = useSession();
  const [users, setUsers] = useState<UserRow[] | null>(null);
  const [error, setError] = useState("");
  const [name, setName] = useState("");
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [role, setRole] = useState<Role>("viewer");
  const [adding, setAdding] = useState(false);

  async function reload() {
    try {
      setUsers(await api.listUsers());
    } catch (err) {
      setError(errorText(err));
    }
  }

  useEffect(() => {
    let current = true;
    api.listUsers().then(
      (list) => {
        if (current) setUsers(list);
      },
      (err: unknown) => {
        if (current) setError(errorText(err));
      },
    );
    return () => {
      current = false;
    };
  }, []);

  async function add(e: FormEvent) {
    e.preventDefault();
    setAdding(true);
    setError("");
    try {
      await api.createUser({ username: username.trim(), name: name.trim(), password, role });
      setName("");
      setUsername("");
      setPassword("");
      setRole("viewer");
      await reload();
    } catch (err) {
      setError(errorText(err));
    } finally {
      setAdding(false);
    }
  }

  return (
    <>
      <header className="page-head">
        <div>
          <h1>Users</h1>
        </div>
      </header>
      <ErrorText message={error} />

      <section className="panel">
        <div className="panel-head">
          <h2>Add user</h2>
        </div>
        <form className="actions" onSubmit={add}>
          <label className="field">
            <span>Name</span>
            <input
              maxLength={100}
              placeholder="Display name"
              value={name}
              onChange={(e) => setName(e.target.value)}
            />
          </label>
          <label className="field">
            <span>Username</span>
            <input
              required
              autoComplete="off"
              minLength={3}
              maxLength={64}
              pattern="[A-Za-z0-9._\-]+"
              value={username}
              onChange={(e) => setUsername(e.target.value)}
            />
          </label>
          <label className="field">
            <span>Password (at least 12 characters)</span>
            <input
              type="password"
              autoComplete="new-password"
              required
              minLength={12}
              value={password}
              onChange={(e) => setPassword(e.target.value)}
            />
          </label>
          <label className="field">
            <span>Role</span>
            <select value={role} onChange={(e) => setRole(e.target.value as Role)}>
              {ROLES.map((r) => (
                <option key={r} value={r}>
                  {ROLE_LABEL[r]}
                </option>
              ))}
            </select>
          </label>
          <button className="btn" type="submit" disabled={adding}>
            Add user
          </button>
        </form>
      </section>

      {users === null && !error && <p className="hint">Loading…</p>}
      {users !== null && (
        <section className="panel">
          <div className="scroll">
            <table>
              <thead>
                <tr>
                  <th>Name</th>
                  <th>Username</th>
                  <th>Role</th>
                  <th>Created</th>
                  <th>
                    <span className="sr-only">Actions</span>
                  </th>
                </tr>
              </thead>
              <tbody>
                {users.map((u) => (
                  <UserLine
                    key={u.id}
                    user={u}
                    isMe={u.username === me.username}
                    onChanged={reload}
                    onAccountUpdated={onAccountUpdated}
                    onError={setError}
                  />
                ))}
              </tbody>
            </table>
          </div>
        </section>
      )}
    </>
  );
}

// UserLine is one row: the display name, role select, and forms to edit name, set a password or delete the user.
function UserLine({
  user,
  isMe,
  onChanged,
  onAccountUpdated,
  onError,
}: {
  user: UserRow;
  isMe: boolean;
  onChanged: () => Promise<void>;
  onAccountUpdated?: (next: Account) => void;
  onError: (message: string) => void;
}) {
  const [busy, setBusy] = useState(false);
  const [editingName, setEditingName] = useState(false);
  const [nextName, setNextName] = useState(user.name);
  const [settingPassword, setSettingPassword] = useState(false);
  const [next, setNext] = useState("");
  const [confirming, setConfirming] = useState(false);

  async function run(action: () => Promise<unknown>, after?: () => void) {
    setBusy(true);
    onError("");
    try {
      await action();
      after?.();
      await onChanged();
    } catch (err) {
      onError(errorText(err));
    } finally {
      setBusy(false);
    }
  }

  return (
    <tr>
      <td>
        {editingName ? (
          <form
            className="actions"
            onSubmit={(e) => {
              e.preventDefault();
              run(
                async () => {
                  const updated = await api.updateUser(user.id, { name: nextName.trim() });
                  if (isMe && onAccountUpdated) {
                    onAccountUpdated({ username: updated.username, name: updated.name, role: updated.role });
                  }
                },
                () => setEditingName(false),
              );
            }}
          >
            <input
              aria-label={`Name for ${user.username}`}
              maxLength={100}
              autoFocus
              value={nextName}
              onChange={(e) => setNextName(e.target.value)}
            />
            <button className="btn small" type="submit" disabled={busy}>
              Save
            </button>
            <button
              className="btn quiet small"
              type="button"
              disabled={busy}
              onClick={() => {
                setNextName(user.name);
                setEditingName(false);
              }}
            >
              Cancel
            </button>
          </form>
        ) : (
          user.name || <span className="hint">—</span>
        )}
      </td>
      <td>
        {user.username}
        {isMe && <span className="hint"> (you)</span>}
      </td>
      <td>
        <select
          aria-label={`Role of ${user.username}`}
          value={user.role}
          disabled={busy}
          onChange={(e) => run(() => api.updateUser(user.id, { role: e.target.value as Role }))}
        >
          {ROLES.map((r) => (
            <option key={r} value={r}>
              {ROLE_LABEL[r]}
            </option>
          ))}
        </select>
      </td>
      <td>{formatReceived(user.createdAt)}</td>
      <td>
        {!editingName && !settingPassword && !confirming && (
          <div className="actions">
            <button
              className="linkbtn"
              disabled={busy}
              onClick={() => {
                setNextName(user.name);
                setEditingName(true);
              }}
            >
              Edit name
            </button>
            {/* Your own password changes in the profile menu, which keeps this session; here it would end it. */}
            {!isMe && (
              <button className="linkbtn" disabled={busy} onClick={() => setSettingPassword(true)}>
                Set password
              </button>
            )}
            {!isMe && (
              <button className="linkbtn" disabled={busy} onClick={() => setConfirming(true)}>
                Delete
              </button>
            )}
          </div>
        )}
        {settingPassword && (
          <form
            className="actions"
            onSubmit={(e) => {
              e.preventDefault();
              run(
                () => api.updateUser(user.id, { password: next }),
                () => {
                  setNext("");
                  setSettingPassword(false);
                },
              );
            }}
          >
            <input
              type="password"
              aria-label={`New password for ${user.username}`}
              autoComplete="new-password"
              required
              minLength={12}
              value={next}
              onChange={(e) => setNext(e.target.value)}
            />
            <button className="btn small" type="submit" disabled={busy}>
              Save
            </button>
            <button
              className="btn quiet small"
              type="button"
              disabled={busy}
              onClick={() => {
                setNext("");
                setSettingPassword(false);
              }}
            >
              Cancel
            </button>
          </form>
        )}
        {confirming && (
          <div className="actions">
            <span>Delete {user.username}?</span>
            <button
              className="btn small"
              disabled={busy}
              onClick={() => run(() => api.deleteUser(user.id), () => setConfirming(false))}
            >
              Delete
            </button>
            <button className="btn quiet small" disabled={busy} onClick={() => setConfirming(false)}>
              Cancel
            </button>
          </div>
        )}
      </td>
    </tr>
  );
}
