import { useEffect, useState } from "react";
import {
  api,
  type Api,
  type Bucket,
  type DashboardRange,
  type MeasureOp,
  type SavedReport,
  type TileAccent,
  type TileWidth,
} from "./api";
import { recordsText } from "./ChartParts";
import { ErrorText } from "./common";
import { buildCsv, csvFileName, downloadCsv, type CsvGroup } from "./csv";
import { accentFor, compareValues, previousWindow, rangeText, tileBody, tileFromDashboard } from "./dashboardModel";
import { decimalMark, formatValue } from "./format";
import { GroupChart, GroupTable, Headline, Notes, SampleTable, savedView, viewItems } from "./ReportOutput";
import { useReportRun } from "./useReportRun";

const TILE_ROWS = 10; // a table tile shows at most this many rows
const NUMBER_TYPES = ["number", "integer", "decimal"];
const BUCKET_OPTIONS: { value: Bucket; label: string }[] = [
  { value: "day", label: "Daily" },
  { value: "week", label: "Weekly" },
  { value: "month", label: "Monthly" },
  { value: "year", label: "Yearly" },
];

function tileClass(width: TileWidth, extra = ""): string {
  const base = width === "full" ? "panel tile w-full full" : `panel tile w-${width}`;
  return extra ? `${base} ${extra}` : base;
}

function KpiIcon({ op, accent }: { op: MeasureOp; accent: TileAccent }) {
  return (
    <i className={`kpi-icon ${accent}`} aria-hidden="true">
      {op === "sum" && (
        <svg viewBox="0 0 24 24">
          <path d="M3 7h15a2 2 0 0 1 2 2v9a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2h11v3M16 14h4" />
        </svg>
      )}
      {op === "count" && (
        <svg viewBox="0 0 24 24">
          <path d="M12 3 3 8l9 5 9-5-9-5ZM3 12l9 5 9-5M3 16l9 5 9-5" />
        </svg>
      )}
      {op === "avg" && (
        <svg viewBox="0 0 24 24">
          <path d="M4 17l5-5 4 4 7-8M16 8h4v4" />
        </svg>
      )}
      {(op === "min" || op === "max") && (
        <svg viewBox="0 0 24 24">
          <path d="M4 20h16M7 16v-5M12 16V7M17 16v-8" />
        </svg>
      )}
    </i>
  );
}

// DashboardTile runs one saved report by itself, on the dashboard's schedule, and draws it as a KPI card, chart or table.
// Every role runs it through the saved report's run route. report is undefined when the report was deleted.
export function DashboardTile({
  report,
  index,
  width,
  accent,
  apis,
  range,
  override,
  everyMs,
  reloadTick,
  onUpdated,
}: {
  report: SavedReport | undefined;
  index: number;
  width: TileWidth;
  accent?: TileAccent;
  apis: Api[];
  range: DashboardRange | null; // the dashboard's range, null for all time
  override: boolean; // the dashboard applies its range to every report
  everyMs: number; // 0 is off
  reloadTick: number;
  onUpdated: (at: Date) => void;
}) {
  const id = report?.id;
  const [bucketOverride, setBucketOverride] = useState<Bucket | null>(null);
  const [delta, setDelta] = useState<{ text: string; tone: "up" | "down" | "flat"; label: string } | null>(null);

  useEffect(() => {
    setBucketOverride(null);
    setDelta(null);
  }, [id]);

  const body = report === undefined ? {} : tileBody(report.definition, range, override, bucketOverride);
  const fromDashboard = report !== undefined && tileFromDashboard(report.definition, override);
  const query = id === undefined ? null : `${id}:${reloadTick}:${JSON.stringify(body)}`;
  const load = id === undefined ? null : (signal: AbortSignal) => api.runSavedReport(id, body, signal);
  const { result, error, loading, updatedAt } = useReportRun(query, everyMs, load);

  useEffect(() => {
    if (updatedAt) onUpdated(updatedAt);
  }, [updatedAt, onUpdated]);

  const isKpi = report?.definition.chart === "number";
  const prev =
    report && isKpi && result ? previousWindow(report.definition, range, override, result.ranAt) : null;
  const prevKey = prev ? JSON.stringify(prev.range) : "";

  useEffect(() => {
    if (!id || !isKpi || !result || !prev) {
      setDelta(null);
      return;
    }
    const ctrl = new AbortController();
    api
      .runSavedReport(id, { tz: report.definition.tz, range: prev.range }, ctrl.signal)
      .then(
        (prevRes) => {
          const cmp = compareValues(result.total.value, prevRes.total.value);
          setDelta(cmp ? { ...cmp, label: prev.label } : null);
        },
        () => {
          if (!ctrl.signal.aborted) setDelta(null);
        },
      );
    return () => ctrl.abort();
  }, [id, isKpi, report?.definition.tz, result?.ranAt, result?.total.value, prevKey]);

  if (report === undefined) {
    return (
      <section className={tileClass(width)}>
        <div className="panel-head">
          <h2>Report</h2>
        </div>
        <p className="hint">This report no longer exists</p>
      </section>
    );
  }

  const saved = savedView(report.name, report.definition, apis);
  const activeBucket = saved.bucket && bucketOverride ? bucketOverride : saved.bucket;
  const view = activeBucket !== saved.bucket ? { ...saved, bucket: activeBucket } : saved;
  const items = result ? viewItems(result, view) : [];
  const charted = view.chart === "bar" || view.chart === "line" || view.chart === "donut";
  const canExport = result !== null && (result.rows.length > 0 || result.total.value !== null);

  function exportCsv() {
    if (!result) return;
    const group: CsvGroup | null = view.group
      ? { name: view.group.name, numeric: NUMBER_TYPES.includes(view.group.type) }
      : null;
    const text = buildCsv(result, { group, decimals: result.decimals, decimalComma: decimalMark() === "," });
    downloadCsv(csvFileName(report!.name), text);
  }

  if (isKpi) {
    const resolvedAccent = accentFor(accent, index);
    return (
      <section className={tileClass(width, loading ? "kpi reloading" : "kpi")}>
        <KpiIcon op={view.op} accent={resolvedAccent} />
        <div className="kpi-body">
          <div className="kpi-title">
            <a href={`#/reports/${report.id}`}>{report.name}</a>
          </div>
          <ErrorText message={error} />
          {result === null && !error && <p className="hint">Loading…</p>}
          {result && (
            <>
              <div className="kpi-value">{formatValue(result.total.value, view.op, result.decimals)}</div>
              <div className="kpi-meta">
                {delta ? (
                  <span className={`kpi-delta ${delta.tone}`}>
                    {delta.text} <small>vs {delta.label}</small>
                  </span>
                ) : (
                  <span className="hint">{recordsText(result.total.count)}</span>
                )}
              </div>
              {fromDashboard && <p className="hint kpi-range">Range: {rangeText(range)}</p>}
            </>
          )}
        </div>
      </section>
    );
  }

  return (
    <section className={tileClass(width)}>
      <div className="panel-head">
        <div>
          <h2>
            <a href={`#/reports/${report.id}`}>{report.name}</a>
          </h2>
          {fromDashboard && <p className="hint tile-range">Dashboard range: {rangeText(range)}</p>}
        </div>
        <div className="tile-controls">
          {saved.bucket !== null && (
            <select
              aria-label="Time grouping"
              className="bucket-select"
              value={activeBucket ?? "day"}
              onChange={(e) => setBucketOverride(e.target.value as Bucket)}
            >
              {BUCKET_OPTIONS.map((b) => (
                <option key={b.value} value={b.value}>
                  {b.label}
                </option>
              ))}
            </select>
          )}
          <button className="btn quiet small" disabled={!canExport} onClick={exportCsv}>
            CSV
          </button>
        </div>
      </div>
      <ErrorText message={error} />
      {result === null && !error && <p className="hint">Loading…</p>}
      {result && (
        <div className={loading ? "preview-body reloading" : "preview-body"} aria-busy={loading}>
          <Headline result={result} op={view.op} />
          {charted && view.group && items.length > 0 && (
            <GroupChart
              items={items}
              kind={view.chart === "line" ? "line" : view.chart === "donut" ? "donut" : "bar"}
              bucket={view.bucket}
              title={report.name}
              totalText={formatValue(result.total.value, view.op, result.decimals)}
              op={view.op}
              decimals={result.decimals}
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
