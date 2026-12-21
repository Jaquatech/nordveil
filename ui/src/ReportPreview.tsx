import type { ReportResult } from "./api";
import { ErrorText } from "./common";
import { csvFileName, buildCsv, downloadCsv, type CsvGroup } from "./csv";
import { decimalMark, formatClock, formatValue } from "./format";
import { GroupChart, GroupTable, Headline, Notes, SampleTable, viewItems, type PreviewView } from "./ReportOutput";
import { useReportRun } from "./useReportRun";

const NUMBER_TYPES = ["number", "integer", "decimal"];

// ReportPreview runs the report by itself and shows the headline, notes, chart, rows and latest records.
// query is the key of the run (null: nothing to run yet); load runs it. Runs again when query changes, and on everyMs.
// reportName names the CSV file that Export CSV downloads from the result on screen.
export function ReportPreview({
  query,
  load,
  everyMs,
  view,
  reportName,
}: {
  query: string | null;
  load: ((signal: AbortSignal) => Promise<ReportResult>) | null;
  everyMs: number;
  view: PreviewView;
  reportName: string;
}) {
  const { result, error, loading, updatedAt } = useReportRun(query, everyMs, load);

  if (query === null) {
    return (
      <section className="panel">
        <p className="hint">Finish the report to see a preview: an API, a field to show, and values for each filter.</p>
      </section>
    );
  }

  const items = result ? viewItems(result, view) : [];
  const numberOnly = view.chart === "number";
  const charted = !numberOnly && (view.chart === "bar" || view.chart === "line" || view.chart === "donut");
  const canExport = result !== null && (result.rows.length > 0 || result.total.value !== null);

  function exportCsv() {
    if (!result) return;
    const group: CsvGroup | null = view.group
      ? { name: view.group.name, numeric: NUMBER_TYPES.includes(view.group.type) }
      : null;
    const text = buildCsv(result, { group, decimals: result.decimals, decimalComma: decimalMark() === "," });
    downloadCsv(csvFileName(reportName), text);
  }

  return (
    <div className="preview">
      <ErrorText message={error} />
      {result === null && !error && <p className="hint">Loading…</p>}
      {result && (
        <div className={loading ? "preview-body reloading" : "preview-body"} aria-busy={loading}>
          <section className="panel">
            <Headline result={result} op={view.op} />
            <Notes result={result} />
            <div className="actions">
              <button className="btn quiet small" disabled={!canExport} onClick={exportCsv}>
                Export CSV
              </button>
            </div>
          </section>

          {charted && !view.group && (
            <section className="panel">
              <p className="hint">Group the report by a field to see a chart.</p>
            </section>
          )}
          {charted && view.group && items.length > 0 && (
            <section className="panel">
              <div className="panel-head">
                <h2>{view.title}</h2>
              </div>
              <GroupChart
                items={items}
                kind={view.chart === "line" ? "line" : view.chart === "donut" ? "donut" : "bar"}
                bucket={view.bucket}
                title={view.title}
                totalText={formatValue(result.total.value, view.op, result.decimals)}
                op={view.op}
                decimals={result.decimals}
              />
            </section>
          )}

          {!numberOnly && view.group && items.length > 0 && (
            <section className="panel">
              <GroupTable group={view.group} items={items} />
            </section>
          )}

          {!numberOnly && result.sample.length > 0 && (
            <section className="panel">
              <div className="panel-head">
                <h2>Latest matching records</h2>
              </div>
              <SampleTable sample={result.sample} fields={view.fields} />
            </section>
          )}
        </div>
      )}
      {updatedAt && <p className="hint">Updated {formatClock(updatedAt)}</p>}
    </div>
  );
}
