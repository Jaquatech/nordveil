import { useEffect, useState } from "react";
import { api, errorText, type DqCounts, type DqSaved, type DqRecordStatus } from "./api";
import { formatDiff, formatPercent, pct } from "./anonModel";
import { ErrorText } from "./common";
import { statusInfo, STATUSES, sumCounts } from "./dqModel";

const RECORD_STATUSES = STATUSES.filter((s) => s.key !== "skipped");

// diffClass colours a change in percentage points: green when it is for the better, red when for the worse,
// with the sign in the text as well. Only "ok" is better when it rises.
function diffClass(status: DqRecordStatus, diff: number): string {
  if (Math.abs(diff) < 0.05) return "diff";
  return (status === "ok") === diff > 0 ? "diff good" : "diff bad";
}

function Cell({ counts, status }: { counts: DqCounts; status: DqRecordStatus }) {
  const total = counts.ok + counts.invalid + counts.missing;
  return (
    <>
      {counts[status].toLocaleString()} <span className="hint">{formatPercent(pct(counts[status], total))}</span>
    </>
  );
}

// DqCompare puts two saved results side by side: the record statuses, and the share of invalid values per field
// the two have in common.
export function DqCompare({ a, b, backHref = "#/dq" }: { a: number; b: number; backHref?: string }) {
  const [pair, setPair] = useState<[DqSaved, DqSaved] | null>(null);
  const [error, setError] = useState("");

  useEffect(() => {
    let current = true;
    Promise.all([api.getDqRun(a), api.getDqRun(b)]).then(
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
            {backHref === "#/dq-reports" ? "Back to data quality reports" : "Back to data quality"}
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
  const fieldsOf = (s: DqSaved) => s.result.fields.map((f) => f.name);
  const common = fieldsOf(x).filter((n) => fieldsOf(y).includes(n));
  const sameFields = fieldsOf(x).length === fieldsOf(y).length && common.length === fieldsOf(x).length;
  const invalidShare = (s: DqSaved, name: string) => {
    const f = s.result.fields.find((r) => r.name === name)!;
    return pct(f.invalid, sumCounts(f));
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
              {RECORD_STATUSES.map((s) => {
                const key = s.key as DqRecordStatus;
                const diff = pct(y.result.records[key], y.result.total) - pct(x.result.records[key], x.result.total);
                return (
                  <tr key={s.key}>
                    <td>
                      <i className="dot" style={{ background: s.color }} aria-hidden="true" /> {s.label}
                    </td>
                    <td>
                      <Cell counts={x.result.records} status={key} />
                    </td>
                    <td>
                      <Cell counts={y.result.records} status={key} />
                    </td>
                    <td className={diffClass(key, diff)}>{formatDiff(diff)}</td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      </section>
      <section className="panel">
        <h2>{statusInfo("invalid").label} per field</h2>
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
                  const diff = invalidShare(y, name) - invalidShare(x, name);
                  return (
                    <tr key={name}>
                      <td className="mono">{name}</td>
                      <td>{formatPercent(invalidShare(x, name))}</td>
                      <td>{formatPercent(invalidShare(y, name))}</td>
                      <td className={diffClass("invalid", diff)}>{formatDiff(diff)}</td>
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
