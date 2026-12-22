import { useEffect, useState } from "react";
import { api, errorText, type Api, type SavedDashboard, type SavedReport } from "./api";
import { ErrorText, go } from "./common";
import { rangeText, REFRESH_OPTIONS } from "./dashboardModel";
import { formatReceived } from "./format";
import { effectiveDashboardGroup } from "./groupModel";
import { canBuild, useSession } from "./session";

function refreshLabel(seconds: number): string {
  return REFRESH_OPTIONS.find((o) => o.value === seconds)?.label ?? `${seconds} s`;
}

// DashboardsPage lists the dashboards full width, with subtitle, tile count, default range and refresh interval.
export function DashboardsPage() {
  const build = canBuild(useSession().role);
  const [dashboards, setDashboards] = useState<SavedDashboard[] | null>(null);
  const [reports, setReports] = useState<SavedReport[]>([]);
  const [apis, setApis] = useState<Api[]>([]);
  const [error, setError] = useState("");

  useEffect(() => {
    let current = true;
    Promise.all([api.listDashboards(), api.listReports(), api.listApis()]).then(
      ([list, reportList, apiList]) => {
        if (!current) return;
        setDashboards(list);
        setReports(reportList);
        setApis(apiList);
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
    <div className="dash-page">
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
                  <th>Group</th>
                  <th>Tiles</th>
                  <th>Default range</th>
                  <th>Refresh</th>
                  <th>Last updated</th>
                  <th />
                </tr>
              </thead>
              <tbody>
                {dashboards.map((d) => (
                  <tr key={d.id}>
                    <td>
                      <a href={`#/dashboards/${d.id}`}>
                        <strong>{d.name}</strong>
                      </a>
                      {d.definition.description && <div className="hint">{d.definition.description}</div>}
                    </td>
                    <td>{effectiveDashboardGroup(d, reports, apis)}</td>
                    <td>{d.definition.tiles.length}</td>
                    <td>{rangeText(d.definition.range ?? null)}</td>
                    <td>
                      <span className={d.definition.refreshSeconds > 0 ? "badge live" : "badge draft"}>
                        {refreshLabel(d.definition.refreshSeconds)}
                      </span>
                    </td>
                    <td>{formatReceived(d.updatedAt)}</td>
                    <td>
                      <div className="actions">
                        <a className="btn quiet small" href={`#/dashboards/${d.id}`}>
                          Open
                        </a>
                        {build && (
                          <a className="btn quiet small" href={`#/dashboards/${d.id}/edit`}>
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
    </div>
  );
}
