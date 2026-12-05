import { useCallback, useEffect, useState } from "react";
import { api, errorText, type Api, type SavedDashboard, type SavedReport } from "./api";
import { ErrorText, go } from "./common";
import { windowFrom, WINDOWS, type WindowKey } from "./dashboardModel";
import { formatClock } from "./format";
import { DashboardTile } from "./DashboardTile";
import { canBuild, useSession } from "./session";

// DashboardView shows one dashboard: its tiles run on its own schedule, under a time window chosen here.
// The window is not saved. It replaces each report's range while it is on. Only roles that can build see Edit.
export function DashboardView({ id }: { id: number }) {
  const build = canBuild(useSession().role);
  const [dash, setDash] = useState<SavedDashboard | null>(null);
  const [reports, setReports] = useState<SavedReport[]>([]);
  const [apis, setApis] = useState<Api[]>([]);
  const [loadError, setLoadError] = useState("");
  const [win, setWin] = useState<{ key: WindowKey; from: string | null }>({ key: "all", from: null });
  const [updated, setUpdated] = useState<Date | null>(null);

  useEffect(() => {
    let current = true;
    Promise.all([api.getDashboard(id), api.listReports(), api.listApis()]).then(
      ([d, r, a]) => {
        if (!current) return;
        setDash(d);
        setReports(r);
        setApis(a);
      },
      (err: unknown) => {
        if (current) setLoadError(errorText(err));
      },
    );
    return () => {
      current = false;
    };
  }, [id]);

  // The dashboard shows when any tile last updated. Stable, so tiles do not rerun because of it.
  const onUpdated = useCallback(
    (at: Date) => setUpdated((prev) => (prev && prev.getTime() > at.getTime() ? prev : at)),
    [],
  );

  if (loadError) {
    return (
      <>
        <header className="page-head">
          <div>
            <h1>Dashboard</h1>
          </div>
        </header>
        <ErrorText message={loadError} />
        <p>
          <a href="#/dashboards">Back to dashboards</a>
        </p>
      </>
    );
  }
  if (dash === null) return <p className="hint">Loading…</p>;

  const everyMs = dash.definition.refreshSeconds * 1000;
  const tiles = dash.definition.tiles;

  return (
    <>
      <header className="page-head">
        <div>
          <h1>{dash.name}</h1>
          {updated && <p className="sub hint">Updated {formatClock(updated)}</p>}
        </div>
        <div className="actions">
          <label className="field">
            <span>Time window</span>
            <select
              value={win.key}
              onChange={(e) => {
                const key = e.target.value as WindowKey;
                setWin({ key, from: windowFrom(key, new Date()) });
              }}
            >
              {WINDOWS.map((w) => (
                <option key={w.value} value={w.value}>
                  {w.label}
                </option>
              ))}
            </select>
          </label>
          {build && (
            <button className="btn quiet" onClick={() => go(`#/dashboards/${id}/edit`)}>
              Edit
            </button>
          )}
        </div>
      </header>

      {tiles.length === 0 && (
        <section className="panel">
          <div className="empty">
            <p>
              <strong>This dashboard has no tiles yet</strong>
            </p>
            {build && (
              <button className="btn" onClick={() => go(`#/dashboards/${id}/edit`)}>
                Edit dashboard
              </button>
            )}
          </div>
        </section>
      )}
      <div className="dash-grid">
        {tiles.map((t, i) => (
          <DashboardTile
            key={`${t.reportId}-${i}`}
            report={reports.find((r) => r.id === t.reportId)}
            width={t.width}
            apis={apis}
            from={win.from}
            everyMs={everyMs}
            onUpdated={onUpdated}
          />
        ))}
      </div>
    </>
  );
}
