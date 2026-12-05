import { useEffect, useState } from "react";
import { api, errorText, type SavedDashboard } from "./api";
import { ErrorText, go } from "./common";
import { formatReceived } from "./format";
import { canBuild, useSession } from "./session";

// DashboardsPage lists the dashboards, with how many tiles each one has and when it was last changed.
// Only roles that can build dashboards see the button to make one.
export function DashboardsPage() {
  const build = canBuild(useSession().role);
  const [dashboards, setDashboards] = useState<SavedDashboard[] | null>(null);
  const [error, setError] = useState("");

  useEffect(() => {
    let current = true;
    api.listDashboards().then(
      (list) => {
        if (current) setDashboards(list);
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
          <h1>Dashboards</h1>
        </div>
        {build && (
          <div className="actions">
            <button className="btn" onClick={() => go("#/dashboards/new")}>
              New dashboard
            </button>
          </div>
        )}
      </header>
      <ErrorText message={error} />
      {dashboards === null && !error && <p className="hint">Loading…</p>}
      {dashboards !== null && dashboards.length === 0 && (
        <section className="panel">
          <div className="empty">
            <p>
              <strong>No dashboards yet</strong>
            </p>
            <p className="hint">
              A dashboard shows saved reports as tiles and keeps them up to date. First <a href="#/reports">save a report</a>,
              then add it to a dashboard.
            </p>
            {build && (
              <button className="btn" onClick={() => go("#/dashboards/new")}>
                New dashboard
              </button>
            )}
          </div>
        </section>
      )}
      {dashboards !== null && dashboards.length > 0 && (
        <section className="panel">
          <div className="scroll">
            <table>
              <thead>
                <tr>
                  <th>Name</th>
                  <th>Tiles</th>
                  <th>Last updated</th>
                </tr>
              </thead>
              <tbody>
                {dashboards.map((d) => (
                  <tr key={d.id}>
                    <td>
                      <a href={`#/dashboards/${d.id}`}>{d.name}</a>
                    </td>
                    <td>{d.definition.tiles.length}</td>
                    <td>{formatReceived(d.updatedAt)}</td>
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
