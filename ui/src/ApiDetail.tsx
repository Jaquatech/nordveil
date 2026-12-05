import { useEffect, useState, type FormEvent } from "react";
import { api, errorText, type Api, type Field } from "./api";
import { ErrorText, StatusBadge, go } from "./common";
import { exampleRecord, psQuote } from "./format";
import { RecordsPanel } from "./Records";

// ApiDetail shows one API: its fields, release, client tokens, how to send data, and the incoming records.
// Leaving the page (or changing the slug) unmounts it, which drops any token shown.
export function ApiDetail({ slug }: { slug: string }) {
  const [item, setItem] = useState<Api | null>(null);
  const [loadError, setLoadError] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  useEffect(() => {
    let current = true;
    api.listApis().then(
      (list) => {
        if (!current) return;
        const found = list.find((a) => a.slug === slug);
        if (found) setItem(found);
        else setLoadError("No API with this slug.");
      },
      (err: unknown) => {
        if (current) setLoadError(errorText(err));
      },
    );
    return () => {
      current = false;
    };
  }, [slug]);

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

  async function release() {
    setBusy(true);
    setError("");
    try {
      const res = await api.release(slug);
      setItem((prev) => (prev ? { ...prev, schemaVersion: res.schemaVersion } : prev));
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
          </p>
        </div>
        <div className="actions">
          <button className="btn" onClick={release} disabled={busy}>
            Release
          </button>
        </div>
      </header>
      <ErrorText message={error} />
      <FieldsPanel fields={item.fields} />
      <TokensPanel slug={item.slug} />
      <SendPanel slug={item.slug} fields={item.fields} />
      <RecordsPanel slug={item.slug} fields={item.fields} />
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
                <td>{f.type}</td>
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

  async function create(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError("");
    setCopyNote("");
    try {
      const res = await api.createToken(slug, label.trim());
      setToken(res.token);
      setLabel("");
    } catch (err) {
      setError(errorText(err));
    } finally {
      setBusy(false);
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
