import { useCallback, useEffect, useState, type FormEvent } from "react";
import { api, errorText, type ClientToken, type Field } from "./api";
import { fieldType } from "./format";
import { ErrorText, StatusBadge, go, useApi } from "./common";
import { exampleRecord, formatReceived, psQuote } from "./format";
import { RecordsPanel } from "./Records";

// ApiDetail shows one API: its fields, release, client tokens, how to send data, the incoming records, and deletion.
// Leaving the page (or changing the slug) unmounts it, which drops any token shown.
export function ApiDetail({ slug }: { slug: string }) {
  const { item, setItem, loadError } = useApi(slug);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  if (!item) {
    return loadError ? (
      <>
        <ErrorText message={loadError} />
        <button className="linkbtn" onClick={() => go("#/apis")}>
          Back to APIs
        </button>
      </>
    ) : (
      <p className="hint">Loading…</p>
    );
  }

  // Data is received and reported with the released schema until the next release.
  const active = item.releasedFields ?? item.fields;

  async function release() {
    setBusy(true);
    setError("");
    try {
      const res = await api.release(slug);
      setItem((prev) =>
        prev ? { ...prev, schemaVersion: res.schemaVersion, releasedFields: prev.fields, unreleasedChanges: false } : prev,
      );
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
          <h1>{item.name}</h1>
          <p className="sub">
            <span className="mono">{item.slug}</span> <StatusBadge schemaVersion={item.schemaVersion} />
            {item.unreleasedChanges && (
              <>
                {" "}
                <span className="badge tag">Unreleased changes</span>
              </>
            )}
          </p>
        </div>
        <div className="actions">
          <button className="btn quiet" onClick={() => go(`#/apis/${encodeURIComponent(slug)}/quality`)}>
            Data quality
          </button>
          <button className="btn quiet" onClick={() => go(`#/apis/${encodeURIComponent(slug)}/edit`)}>
            Edit
          </button>
          <button className="btn" onClick={release} disabled={busy}>
            Release
          </button>
        </div>
      </header>
      <ErrorText message={error} />
      {item.unreleasedChanges && (
        <p className="hint">
          Records are still received with the released fields. Release the API to apply your changes.
        </p>
      )}
      <FieldsPanel fields={item.fields} />
      <TokensPanel slug={slug} />
      <SendPanel slug={slug} fields={active} />
      <RecordsPanel slug={slug} fields={active} />
      <DeletePanel slug={slug} />
    </>
  );
}

function yesNo(value: boolean): string {
  return value ? "Yes" : "No";
}

function FieldsPanel({ fields }: { fields: Field[] }) {
  return (
    <section className="panel">
      <h2>Fields</h2>
      <div className="scroll">
        <table>
          <thead>
            <tr>
              <th>Name</th>
              <th>Type</th>
              <th>Required</th>
              <th>Reportable</th>
            </tr>
          </thead>
          <tbody>
            {fields.map((f) => (
              <tr key={f.name}>
                <td className="mono">{f.name}</td>
                <td>{fieldType(f)}</td>
                <td>{yesNo(f.required)}</td>
                <td>{yesNo(f.reportable)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </section>
  );
}

function TokensPanel({ slug }: { slug: string }) {
  const [label, setLabel] = useState("");
  const [token, setToken] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [copyNote, setCopyNote] = useState("");
  const [tokens, setTokens] = useState<ClientToken[] | null>(null);
  const [revokeId, setRevokeId] = useState<number | null>(null);

  const refresh = useCallback(async () => {
    try {
      setTokens(await api.listTokens(slug));
    } catch (err) {
      setError(errorText(err));
    }
  }, [slug]);

  useEffect(() => {
    void refresh();
  }, [refresh]);

  async function create(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError("");
    setCopyNote("");
    try {
      const res = await api.createToken(slug, label.trim());
      setToken(res.token);
      setLabel("");
      await refresh();
    } catch (err) {
      setError(errorText(err));
    } finally {
      setBusy(false);
    }
  }

  async function revoke(id: number) {
    setError("");
    try {
      await api.revokeToken(slug, id);
      setRevokeId(null);
      await refresh();
    } catch (err) {
      setError(errorText(err));
    }
  }

  async function copy() {
    try {
      await navigator.clipboard.writeText(token);
      setCopyNote("Copied.");
    } catch {
      setCopyNote("Copy failed. Select the token and copy it.");
    }
  }

  return (
    <section className="panel">
      <h2>Client tokens</h2>
      <form className="row" onSubmit={create}>
        <label className="field">
          <span>Label</span>
          <input value={label} onChange={(e) => setLabel(e.target.value)} placeholder="for example: sensor-01" />
        </label>
        <button className="btn" type="submit" disabled={busy || label.trim() === ""}>
          Create token
        </button>
      </form>
      <ErrorText message={error} />
      {token !== "" && (
        <>
          <div className="secret">
            <code>{token}</code>
            <button className="btn quiet small" onClick={copy}>
              Copy
            </button>
          </div>
          <p className="hint">Copy it now. It is not shown again.</p>
          {copyNote !== "" && (
            <p className="hint" role="status">
              {copyNote}
            </p>
          )}
        </>
      )}
      {tokens !== null && tokens.length === 0 && <p className="hint">No client tokens yet.</p>}
      {tokens !== null && tokens.length > 0 && (
        <div className="scroll">
          <table>
            <thead>
              <tr>
                <th>Label</th>
                <th>Created</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {tokens.map((t) => (
                <tr key={t.id}>
                  <td>{t.label}</td>
                  <td>{formatReceived(t.createdAt)}</td>
                  <td>
                    {revokeId === t.id ? (
                      <div className="actions">
                        <span>Revoke {t.label}?</span>
                        <button className="btn small" onClick={() => revoke(t.id)}>
                          Revoke token
                        </button>
                        <button className="btn quiet small" onClick={() => setRevokeId(null)}>
                          Keep
                        </button>
                      </div>
                    ) : (
                      <button className="btn quiet small" onClick={() => setRevokeId(t.id)}>
                        Revoke
                      </button>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      <p className="hint">Creating or revoking a token takes up to 5 seconds to reach the gateway.</p>
    </section>
  );
}

function SendPanel({ slug, fields }: { slug: string; fields: Field[] }) {
  const url = `http://${window.location.hostname}:6101/v1/ingest/${slug}`;
  const record = psQuote(JSON.stringify(exampleRecord(fields)));
  const script = [
    "$headers = @{ Authorization = 'Bearer <token>' }",
    `$body = '${record}'`,
    `Invoke-RestMethod -Method Post -Uri '${url}' -Headers $headers -ContentType 'application/json' -Body $body`,
  ].join("\n");

  return (
    <section className="panel">
      <h2>Send data</h2>
      <p>
        Ingest URL: <span className="mono">{url}</span>
      </p>
      <pre className="code">{script}</pre>
      <p className="hint">
        {"Replace <token> with a client token from above. A new release or token takes up to 5 seconds to reach the gateway."}
      </p>
    </section>
  );
}

// DeletePanel removes the API with its tokens and records. The button stays off until the slug is typed.
function DeletePanel({ slug }: { slug: string }) {
  const [typed, setTyped] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  async function remove() {
    setBusy(true);
    setError("");
    try {
      await api.deleteApi(slug);
      go("#/apis");
    } catch (err) {
      setError(errorText(err));
      setBusy(false);
    }
  }

  return (
    <section className="panel">
      <h2>Delete API</h2>
      <p>
        Deleting removes this API, its client tokens and all its records permanently. The records cannot be restored.
      </p>
      <label className="field">
        <span>{`Type ${slug} to confirm`}</span>
        <input className="mono" value={typed} onChange={(e) => setTyped(e.target.value)} autoComplete="off" />
      </label>
      <ErrorText message={error} />
      <div className="actions">
        <button className="btn" onClick={remove} disabled={busy || typed !== slug}>
          Delete API
        </button>
      </div>
    </section>
  );
}
