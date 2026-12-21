import { useCallback, useEffect, useState } from "react";
import { api, errorText, type Api, type SavedDashboard, type SavedReport } from "./api";
import { ErrorText, go } from "./common";
import { choiceFromRange, choiceRange, REFRESH_OPTIONS, type RangeChoice } from "./dashboardModel";
import { DashboardTile } from "./DashboardTile";
import { FeedTile } from "./FeedTile";
import { formatClock } from "./format";
import { RangePicker } from "./RangePicker";
import { canBuild, useSession } from "./session";

// DashboardView shows one dashboard full width: its tiles run on its schedule. The date range and refresh
// interval start from the saved defaults and can be changed here for this visit only. Only builders see Edit.
export function DashboardView({ id }: { id: number }) {
  const build = canBuild(useSession().role);
  const [dash, setDash] = useState<SavedDashboard | null>(null);
  const [dashboards, setDashboards] = useState<SavedDashboard[]>([]);
  const [reports, setReports] = useState<SavedReport[]>([]);
  const [apis, setApis] = useState<Api[]>([]);
  const [loadError, setLoadError] = useState("");
  const [choice, setChoice] = useState<RangeChoice>({ kind: "all" });
  const [override, setOverride] = useState(false);
  const [refreshSeconds, setRefreshSeconds] = useState(0);
  const [reloadTick, setReloadTick] = useState(0);
  const [updated, setUpdated] = useState<Date | null>(null);

  useEffect(() => {
    let current = true;
    Promise.all([api.getDashboard(id), api.listDashboards(), api.listReports(), api.listApis()]).then(
      ([d, list, r, a]) => {
        if (!current) return;
        setDash(d);
        setDashboards(list);
        setReports(r);
        setApis(a);
        setChoice(choiceFromRange(d.definition.range ?? null));
        setOverride(d.definition.override ?? false);
        setRefreshSeconds(d.definition.refreshSeconds);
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
      <div className="dash-page">
        <header className="page-head">
          <div>
            <h1>Dashboard</h1>
          </div>
        </header>
        <ErrorText message={loadError} />
        <p>
          <a className="btn quiet small" href="#/dashboards">Back to dashboards</a>
        </p>
      </div>
    );
  }
  if (dash === null) return <p className="hint">Loading…</p>;

  const everyMs = refreshSeconds * 1000;
  const tiles = dash.definition.tiles;
  const range = choiceRange(choice);
  const subtitle = dash.definition.description?.trim();

  return (
    <div className="dash-page">
      {dashboards.length > 1 && (
        <nav className="dash-tabs" aria-label="Switch dashboard">
          {dashboards.map((d) => (
            <a
              key={d.id}
              href={`#/dashboards/${d.id}`}
              className={d.id === id ? "dash-tab on" : "dash-tab"}
              aria-current={d.id === id ? "page" : undefined}
            >
              {d.name}
            </a>
          ))}
        </nav>
      )}

      <header className="page-head dash-head">
        <div>
          <h1>{dash.name}</h1>
          <div className="dash-sub">
            {subtitle && <p className="hint">{subtitle}</p>}
            {refreshSeconds > 0 && (
              <span className="live-pill">
                <i aria-hidden="true" />
                Live
              </span>
            )}
            {updated && <span className="hint">Updated {formatClock(updated)}</span>}
          </div>
        </div>
        <div className="dash-controls">
          <RangePicker choice={choice} onChoice={setChoice} override={override} onOverride={setOverride} />
          <label className="field">
            <span>Refresh</span>
            <select value={refreshSeconds} onChange={(e) => setRefreshSeconds(Number(e.target.value))}>
              {REFRESH_OPTIONS.map((o) => (
                <option key={o.value} value={o.value}>
                  {o.label}
                </option>
              ))}
            </select>
          </label>
          <button className="btn quiet" onClick={() => setReloadTick((n) => n + 1)}>
            Refresh now
          </button>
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
        {tiles.map((t, i) =>
          t.kind === "feed" ? (
            <FeedTile
              key={`feed-${t.api ?? "all"}-${i}`}
              apiSlug={t.api}
              apis={apis}
              width={t.width}
              range={range}
              override={override}
              everyMs={everyMs}
              reloadTick={reloadTick}
              onUpdated={onUpdated}
            />
          ) : (
            <DashboardTile
              key={`${t.reportId}-${i}`}
              index={i}
              report={reports.find((r) => r.id === t.reportId)}
              width={t.width}
              accent={t.accent}
              apis={apis}
              range={range}
              override={override}
              everyMs={everyMs}
              reloadTick={reloadTick}
              onUpdated={onUpdated}
            />
          ),
        )}
      </div>
    </div>
  );
}
