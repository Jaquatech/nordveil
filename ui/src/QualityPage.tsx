import { useEffect, useState } from "react";
import { api, errorText, type QualityField, type QualityReport } from "./api";
import { ErrorText, go } from "./common";
import { formatReceived } from "./format";

// The windows the core accepts, in days. 0 is all time.
const WINDOWS = [
  { days: 1, label: "24 hours" },
  { days: 7, label: "7 days" },
  { days: 30, label: "30 days" },
  { days: 365, label: "Year" },
  { days: 0, label: "All" },
];

// QualityPage shows how complete and valid an API's data is, how much is anonymized, and whether personal data
// seems to have slipped through. Admin only. The core counts values and returns no value, and so does this page.
export function QualityPage({ slug }: { slug: string }) {
  const [days, setDays] = useState(30);
  const [runs, setRuns] = useState(0); // "Run again" bumps this to load the same window again
  const [report, setReport] = useState<QualityReport | null>(null);
  const [busy, setBusy] = useState(true);
  const [error, setError] = useState("");

  useEffect(() => {
    const controller = new AbortController();
    setBusy(true);
    setError("");
    api.quality(slug, days, controller.signal).then(
      (next) => {
        setReport(next);
        setBusy(false);
      },
      (err: unknown) => {
        if (controller.signal.aborted) return;
        setError(errorText(err));
        setBusy(false);
      },
    );
    return () => controller.abort();
  }, [slug, days, runs]);

  return (
    <>
      <header className="page-head">
        <div>
          <h1>Data quality</h1>
          <p className="sub">
            <span className="mono">{slug}</span>
          </p>
        </div>
        <div className="actions">
          <button className="btn quiet" onClick={() => go(`#/apis/${encodeURIComponent(slug)}`)}>
            Back to API
          </button>
        </div>
      </header>

      <section className="panel">
        <div className="panel-head">
          <div className="actions">
            <label className="field">
              <span>Window</span>
              <select value={days} onChange={(e) => setDays(Number(e.target.value))}>
                {WINDOWS.map((w) => (
                  <option key={w.days} value={w.days}>
                    {w.label}
                  </option>
                ))}
              </select>
            </label>
          </div>
          <button className="btn" onClick={() => setRuns((n) => n + 1)} disabled={busy}>
            Run again
          </button>
        </div>
        <p className="hint">Pattern-based checks. They can miss personal data and can flag values that only look like it.</p>
        <ErrorText message={error} />
        {busy && <p className="hint">Running…</p>}
      </section>

      {report !== null && <QualityResult report={report} busy={busy} />}
    </>
  );
}

function QualityResult({ report, busy }: { report: QualityReport; busy: boolean }) {
  return (
    <div className={busy ? "preview-body reloading" : "preview-body"}>
      <section className="panel">
        <div className="stat-grid">
          <Stat label="Records" value={report.records.toLocaleString()} />
          <Stat label="Completeness" value={percentText(report.completeness)} />
          <Stat label="Validity" value={percentText(report.validity)} />
          <Stat label="Anonymized records" value={report.anonymizedRecords.toLocaleString()} />
          <div className="stat">
            <span className="stat-label">Personal data check</span>
            <PrivacyBadge privacy={report.privacy} />
          </div>
        </div>
        <p className="hint">
          Checked {formatReceived(report.ranAt)}. Completeness: present and not null. Validity: present, not null and
          not anonymized, and of the declared type.
        </p>
      </section>

      <section className="panel">
        <h2>Fields</h2>
        {report.truncated && (
          <p className="hint">
            Only the first 200 fields are listed. The personal data check covers all of them.
          </p>
        )}
        <div className="scroll">
          <table>
            <thead>
              <tr>
                <th>Field</th>
                <th>Declared</th>
                <th>Type</th>
                <th>Required</th>
                <th>Present</th>
                <th>Missing</th>
                <th>Null</th>
                <th>Invalid</th>
                <th>Anonymized</th>
                <th>Possible personal data</th>
              </tr>
            </thead>
            <tbody>
              {report.fields.map((f) => (
                <tr key={f.name}>
                  <td className="mono">{f.name}</td>
                  <td>{f.declared ? "Declared" : "Extra"}</td>
                  <td>{f.declared ? f.type : "—"}</td>
                  <td>{f.declared ? (f.required ? "Yes" : "No") : "—"}</td>
                  <td>{f.present.toLocaleString()}</td>
                  <td>{f.declared ? f.missing.toLocaleString() : "—"}</td>
                  <td>{f.nulls.toLocaleString()}</td>
                  <td>{f.declared ? f.invalid.toLocaleString() : "—"}</td>
                  <td>{f.anonymized.toLocaleString()}</td>
                  <td>{piiText(f)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        {report.fields.length === 0 && <p className="hint">No values received in this window.</p>}
      </section>
    </div>
  );
}

function Stat({ label, value }: { label: string; value: string }) {
  return (
    <div className="stat">
      <span className="stat-label">{label}</span>
      <span className="stat-value">{value}</span>
    </div>
  );
}

// PrivacyBadge shows the verdict as text as well as colour.
function PrivacyBadge({ privacy }: { privacy: QualityReport["privacy"] }) {
  if (privacy === "pass") return <span className="badge live">Pass: nothing found</span>;
  if (privacy === "fail") return <span className="badge fail">Fail: possible personal data</span>;
  return <span className="badge draft">No data</span>;
}

function percentText(value: number | null): string {
  return value === null ? "No data" : `${value.toLocaleString(undefined, { maximumFractionDigits: 1 })}%`;
}

// piiText lists the kinds of possible personal data found in a field, with counts. None when there are none.
function piiText(f: QualityField): string {
  const kinds: [string, number][] = [
    ["email", f.pii.email],
    ["personal ID", f.pii.personalId],
    ["phone", f.pii.phone],
    ["IBAN", f.pii.iban],
  ];
  const found = kinds.filter(([, n]) => n > 0).map(([kind, n]) => `${kind} ${n.toLocaleString()}`);
  return found.length === 0 ? "None" : found.join(", ");
}
