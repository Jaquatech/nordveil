import { useEffect, useState } from "react";
import { api, errorText, type AnonCounts, type AnonSaved, type AnonStatus } from "./api";
import { formatDiff, formatPercent, pct, statusInfo, STATUSES, sumCounts } from "./anonModel";
import { ErrorText } from "./common";

// diffClass colours a change in percentage points: green when it is for the better, red when for the worse,
// with the sign in the text as well. Only "ok" is better when it rises.
function diffClass(status: AnonStatus, diff: number): string {
  if (Math.abs(diff) < 0.05) return "diff";
  const rises = diff > 0;
  return (status === "ok") === rises ? "diff good" : "diff bad";
}

function Cell({ counts, status }: { counts: AnonCounts; status: AnonStatus }) {
  return (
    <>
      {counts[status].toLocaleString()} <span className="hint">{formatPercent(pct(counts[status], sumCounts(counts)))}</span>
    </>
  );
}

// AnonCompare puts two saved results side by side: the record statuses, and the share of failed messages per
// field the two have in common.
export function AnonCompare({ a, b, backHref = "#/anon" }: { a: number; b: number; backHref?: string }) {
  const [pair, setPair] = useState<[AnonSaved, AnonSaved] | null>(null);
  const [error, setError] = useState("");

  useEffect(() => {
    let current = true;
    Promise.all([api.getAnonRun(a), api.getAnonRun(b)]).then(
      (p) => {
        if (current) setPair(p);
      },
      (err: unknown) => {
        if (current) setError(errorText(err));
      },
    );
    return () => {
      current = false;
    };
  }, [a, b]);

  const head = (
    <header className="page-head">
      <div>
        <h1>Compare results</h1>
        <p className="sub">
          <a className="btn quiet small" href={backHref}>
            {backHref === "#/anon-reports" ? "Back to anonymization reports" : "Back to anonymization"}
          </a>
        </p>
      </div>
    </header>
  );
  if (!pair) {
    return (
      <>
        {head}
        <ErrorText message={error} />
        {!error && <p className="hint">Loading…</p>}
      </>
    );
  }

  const [x, y] = pair;
  const fieldsOf = (s: AnonSaved) => s.result.fields.map((f) => f.name);
  const common = fieldsOf(x).filter((n) => fieldsOf(y).includes(n));
  const sameFields = fieldsOf(x).length === fieldsOf(y).length && common.length === fieldsOf(x).length;
  const failedShare = (s: AnonSaved, name: string) => {
    const f = s.result.fields.find((r) => r.name === name)!;
    return pct(f.failed, sumCounts(f));
  };

  return (
    <>
      {head}
      {(x.api !== y.api || !sameFields) && (
        <p className="warning" role="note">
          {x.api !== y.api && `These results are from different APIs (${x.api} and ${y.api}). `}
          {!sameFields && "They checked different fields: only the fields in both are compared."}
        </p>
      )}
      <section className="panel">
        <h2>Messages</h2>
        <div className="scroll">
          <table>
            <thead>
              <tr>
                <th>Status</th>
                <th>
                  A: {x.name} ({x.result.total.toLocaleString()})
                </th>
                <th>
                  B: {y.name} ({y.result.total.toLocaleString()})
                </th>
                <th>B compared with A</th>
              </tr>
            </thead>
            <tbody>
              {STATUSES.map((s) => {
                const diff = pct(y.result.records[s.key], y.result.total) - pct(x.result.records[s.key], x.result.total);
                return (
                  <tr key={s.key}>
                    <td>
                      <i className="dot" style={{ background: s.color }} aria-hidden="true" /> {s.label}
                    </td>
                    <td>
                      <Cell counts={x.result.records} status={s.key} />
                    </td>
                    <td>
                      <Cell counts={y.result.records} status={s.key} />
                    </td>
                    <td className={diffClass(s.key, diff)}>{formatDiff(diff)}</td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      </section>
      <section className="panel">
        <h2>{statusInfo("failed").label} per field</h2>
        {common.length === 0 ? (
          <p className="hint">The two results have no field in common.</p>
        ) : (
          <div className="scroll">
            <table>
              <thead>
                <tr>
                  <th>Field</th>
                  <th>A</th>
                  <th>B</th>
                  <th>B compared with A</th>
                </tr>
              </thead>
              <tbody>
                {common.map((name) => {
                  const diff = failedShare(y, name) - failedShare(x, name);
                  return (
                    <tr key={name}>
                      <td className="mono">{name}</td>
                      <td>{formatPercent(failedShare(x, name))}</td>
                      <td>{formatPercent(failedShare(y, name))}</td>
                      <td className={diffClass("failed", diff)}>{formatDiff(diff)}</td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        )}
      </section>
    </>
  );
}
