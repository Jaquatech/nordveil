import { useEffect } from "react";
import type { Api, SavedReport, TileWidth } from "./api";
import { ErrorText } from "./common";
import { withWindow } from "./dashboardModel";
import { GroupChart, GroupTable, Headline, Notes, SampleTable, viewItems, type PreviewView } from "./ReportOutput";
import { findField, isTimeField, RECEIVED, reportFields } from "./reportModel";
import { useReportRun } from "./useReportRun";

const TILE_ROWS = 10; // a table tile shows at most this many rows

// DashboardTile runs one saved report by itself, on the dashboard's schedule, and draws it as the report maker does.
// report is undefined when the report was deleted. A failed run shows its message inside this tile only.
export function DashboardTile({
  report,
  width,
  apis,
  from,
  everyMs,
  onUpdated,
}: {
  report: SavedReport | undefined;
  width: TileWidth;
  apis: Api[];
  from: string | null; // the dashboard's time window, or null for the report's own range
  everyMs: number; // 0 is off
  onUpdated: (at: Date) => void;
}) {
  const definition = report?.definition;
  const query = definition === undefined ? null : JSON.stringify(withWindow(definition, from));
  const { result, error, loading, updatedAt } = useReportRun(query, everyMs);

  useEffect(() => {
    if (updatedAt) onUpdated(updatedAt);
  }, [updatedAt, onUpdated]);

  if (report === undefined || definition === undefined) {
    return (
      <section className={width === "full" ? "panel tile full" : "panel tile"}>
        <div className="panel-head">
          <h2>Report</h2>
        </div>
        <p className="hint">This report no longer exists</p>
      </section>
    );
  }

  const groupBy = definition.groupBy;
  const fields = reportFields(apis.find((a) => a.slug === definition.api));
  const group = groupBy ? (findField(fields, groupBy.field) ?? null) : null;
  const view: PreviewView = {
    title: report.name,
    op: definition.measure.op,
    group,
    bucket: group && isTimeField(group) ? (groupBy?.bucket ?? null) : null,
    chart: definition.chart,
    fields: fields.filter((f) => f.name !== RECEIVED),
  };
  const items = result ? viewItems(result, view) : [];
  const charted = view.chart === "bar" || view.chart === "line";

  return (
    <section className={width === "full" ? "panel tile full" : "panel tile"}>
      <div className="panel-head">
        <h2>
          <a href={`#/reports/${report.id}`}>{report.name}</a>
        </h2>
      </div>
      <ErrorText message={error} />
      {result === null && !error && <p className="hint">Loading…</p>}
      {result && (
        <div className={loading ? "preview-body reloading" : "preview-body"} aria-busy={loading}>
          <Headline result={result} op={view.op} />
          {charted && group && items.length > 0 && (
            <GroupChart
              items={items}
              kind={view.chart === "line" ? "line" : "bar"}
              bucket={view.bucket}
              title={report.name}
            />
          )}
          {charted && !group && <p className="hint">Group the report by a field to see a chart.</p>}
          {view.chart === "table" && group && items.length > 0 && (
            <GroupTable group={group} items={items} limit={TILE_ROWS} />
          )}
          {view.chart === "table" && !group && result.sample.length > 0 && (
            <SampleTable sample={result.sample} fields={view.fields} limit={TILE_ROWS} />
          )}
          <Notes result={result} />
        </div>
      )}
    </section>
  );
}
