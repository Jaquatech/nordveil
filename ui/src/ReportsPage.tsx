import { useEffect, useState } from "react";
import { api, errorText, type Api, type SavedReport } from "./api";
import { ErrorText, go } from "./common";
import { formatReceived } from "./format";
import { apiDisplayName, effectiveReportGroup } from "./groupModel";
import { canBuild, useSession } from "./session";

// ReportsPage lists the saved reports, with the API each one reports on and when it was last changed.
// Only roles that can build reports see the button to make one.
export function ReportsPage() {
  const build = canBuild(useSession().role);
  const [reports, setReports] = useState<SavedReport[] | null>(null);
  const [apis, setApis] = useState<Api[]>([]);
  const [error, setError] = useState("");

  useEffect(() => {
    let current = true;
    Promise.all([api.listReports(), api.listApis()]).then(
      ([list, all]) => {
        if (!current) return;
        setReports(list);
        setApis(all);
      },
      (err: unknown) => {
        if (current) setError(errorText(err));
      },
    );
    return () => {
      current = false;
    };
  }, []);

  return (
    <>
      <header className="page-head">
        <div>
          <h1>Reports</h1>
        </div>
        {build && (
          <div className="actions">
            <button className="btn" onClick={() => go("#/reports/new")}>
              New report
            </button>
          </div>
        )}
      </header>
      <ErrorText message={error} />
      {reports === null && !error && <p className="hint">Loading…</p>}
      {reports !== null && reports.length === 0 && (
        <section className="panel">
          <div className="empty">
            <p>
              <strong>No reports yet</strong>
            </p>
            {build && (
              <button className="btn" onClick={() => go("#/reports/new")}>
                New report
              </button>
            )}
          </div>
        </section>
      )}
      {reports !== null && reports.length > 0 && (
        <section className="panel">
          <div className="scroll">
            <table>
              <thead>
                <tr>
                  <th>Name</th>
                  <th>Group</th>
                  <th>API</th>
                  <th>Last updated</th>
                  <th />
                </tr>
              </thead>
              <tbody>
                {reports.map((r) => (
                  <tr key={r.id}>
                    <td>
                      <a href={`#/reports/${r.id}`}>{r.name}</a>
                    </td>
                    <td>{effectiveReportGroup(r, apis)}</td>
                    <td>{apiDisplayName(r.definition.api, apis)}</td>
                    <td>{formatReceived(r.updatedAt)}</td>
                    <td>
                      <div className="actions">
                        <a className="btn quiet small" href={`#/reports/${r.id}`}>
                          Open
                        </a>
                        {build && (
                          <a className="btn quiet small" href={`#/reports/${r.id}/edit`}>
                            Edit
                          </a>
                        )}
                      </div>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </section>
      )}
    </>
  );
}
