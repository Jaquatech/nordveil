import { useEffect } from "react";
import { api, type Api, type DashboardRange, type SavedReport, type TileWidth } from "./api";
import { ErrorText } from "./common";
import { rangeText, tileBody, tileFromDashboard } from "./dashboardModel";
import { GroupChart, GroupTable, Headline, Notes, SampleTable, savedView, viewItems } from "./ReportOutput";
import { useReportRun } from "./useReportRun";

const TILE_ROWS = 10; // a table tile shows at most this many rows

// DashboardTile runs one saved report by itself, on the dashboard's schedule, and draws it as the report maker does.
// Every role runs it through the saved report's run route. report is undefined when the report was deleted.
// The dashboard's range decides the tile's range when the report follows the dashboard or the dashboard applies it
// to all reports; the tile then says so. A failed run shows its message inside this tile only.
export function DashboardTile({
  report,
  width,
  apis,
  range,
  override,
  everyMs,
  onUpdated,
}: {
  report: SavedReport | undefined;
  width: TileWidth;
  apis: Api[];
  range: DashboardRange | null; // the dashboard's range, null for all time
  override: boolean; // the dashboard applies its range to every report
  everyMs: number; // 0 is off
  onUpdated: (at: Date) => void;
}) {
  const id = report?.id;
  const body = report === undefined ? {} : tileBody(report.definition, range, override);
  const fromDashboard = report !== undefined && tileFromDashboard(report.definition, override);
  const query = id === undefined ? null : `${id}:${JSON.stringify(body)}`;
  const load = id === undefined ? null : (signal: AbortSignal) => api.runSavedReport(id, body, signal);
  const { result, error, loading, updatedAt } = useReportRun(query, everyMs, load);

  useEffect(() => {
    if (updatedAt) onUpdated(updatedAt);
  }, [updatedAt, onUpdated]);

  if (report === undefined) {
    return (
      <section className={width === "full" ? "panel tile full" : "panel tile"}>
        <div className="panel-head">
          <h2>Report</h2>
        </div>
        <p className="hint">This report no longer exists</p>
      </section>
    );
  }

  const view = savedView(report.name, report.definition, apis);
  const items = result ? viewItems(result, view) : [];
  const charted = view.chart === "bar" || view.chart === "line";

  return (
    <section className={width === "full" ? "panel tile full" : "panel tile"}>
      <div className="panel-head">
        <h2>
          <a href={`#/reports/${report.id}`}>{report.name}</a>
        </h2>
      </div>
      {fromDashboard && <p className="hint tile-range">Dashboard range: {rangeText(range)}</p>}
      <ErrorText message={error} />
      {result === null && !error && <p className="hint">Loading…</p>}
      {result && (
        <div className={loading ? "preview-body reloading" : "preview-body"} aria-busy={loading}>
          <Headline result={result} op={view.op} />
          {charted && view.group && items.length > 0 && (
            <GroupChart
              items={items}
              kind={view.chart === "line" ? "line" : "bar"}
              bucket={view.bucket}
              title={report.name}
            />
          )}
          {charted && !view.group && <p className="hint">Group the report by a field to see a chart.</p>}
          {view.chart === "table" && view.group && items.length > 0 && (
            <GroupTable group={view.group} items={items} limit={TILE_ROWS} />
          )}
          {view.chart === "table" && !view.group && result.sample.length > 0 && (
            <SampleTable sample={result.sample} fields={view.fields} limit={TILE_ROWS} />
          )}
          <Notes result={result} />
        </div>
      )}
    </section>
  );
}
