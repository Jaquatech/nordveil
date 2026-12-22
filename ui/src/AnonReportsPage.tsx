import { useEffect, useState } from "react";
import { api, errorText, type AnonRunSummary, type Api } from "./api";
import { formatPercent, pct } from "./anonModel";
import { ErrorText, go } from "./common";
import { formatReceived } from "./format";
import { apiDisplayName } from "./groupModel";
import { isAdmin, useSession } from "./session";

// AnonReportsPage lists saved anonymization reports on the user side (counts and comparison only, no raw records).
export function AnonReportsPage() {
  const admin = isAdmin(useSession().role);
  const [runs, setRuns] = useState<AnonRunSummary[] | null>(null);
  const [apis, setApis] = useState<Api[]>([]);
  const [error, setError] = useState("");
  const [picked, setPicked] = useState<number[]>([]);

  useEffect(() => {
    let current = true;
    Promise.all([api.listAnonRuns(), api.listApis()]).then(
      ([r, a]) => {
        if (!current) return;
        setRuns(r);
        setApis(a);
      },
      (err: unknown) => {
        if (current) setError(errorText(err));
      },
    );
    return () => {
      current = false;
    };
  }, []);

  const pick = (id: number, on: boolean) =>
    setPicked((p) => (on ? [...p.filter((x) => x !== id), id].slice(-2) : p.filter((x) => x !== id)));

  return (
    <>
      <header className="page-head">
        <div>
          <h1>Anonymization</h1>
          <p className="sub">Saved anonymization reports showing aggregate counts and masking rates.</p>
        </div>
        {admin && (
          <div className="actions">
            <a className="btn quiet small" href="#/anon">
              Manage checks in Administration
            </a>
          </div>
        )}
      </header>
      <ErrorText message={error} />
      {runs === null && !error && <p className="hint">Loading…</p>}
      {runs !== null && (
        <section className="panel">
          <div className="panel-head">
            <h2>Saved reports</h2>
            <button
              className="btn quiet small"
              disabled={picked.length !== 2}
              onClick={() => go(`#/anon-reports/compare?a=${picked[0]}&b=${picked[1]}`)}
            >
              Compare selected
            </button>
          </div>
          {runs.length === 0 ? (
            <div className="empty">
              <p>
                <strong>No anonymization reports saved yet</strong>
              </p>
              <p className="hint">
                {admin ? (
                  <>
                    Run and save a check in <a href="#/anon">Administration</a> to share it here.
                  </>
                ) : (
                  "Saved anonymization check results will appear here."
                )}
              </p>
            </div>
          ) : (
            <div className="scroll">
              <table>
                <thead>
                  <tr>
                    <th>
                      <span className="sr-only">Pick to compare</span>
                    </th>
                    <th>Name</th>
                    <th>API</th>
                    <th>Created</th>
                    <th>Anonymized</th>
                    <th>Not anonymized</th>
                    <th />
                  </tr>
                </thead>
                <tbody>
                  {runs.map((r) => (
                    <tr key={r.id}>
                      <td>
                        <input
                          type="checkbox"
                          aria-label={`Pick ${r.name} to compare`}
                          checked={picked.includes(r.id)}
                          onChange={(e) => pick(r.id, e.target.checked)}
                        />
                      </td>
                      <td>
                        <a href={`#/anon-reports/${r.id}`}>{r.name}</a>
                      </td>
                      <td>{apiDisplayName(r.api, apis)}</td>
                      <td>{formatReceived(r.createdAt)}</td>
                      <td>{formatPercent(pct(r.records.ok, r.total))}</td>
                      <td>{formatPercent(pct(r.records.failed, r.total))}</td>
                      <td>
                        <a className="btn quiet small" href={`#/anon-reports/${r.id}`}>
                          Open
                        </a>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </section>
      )}
    </>
  );
}
