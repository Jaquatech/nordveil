import type { Bucket, ChartKind, Field, MeasureOp } from "./api";
import { ErrorText } from "./common";
import { chartItems } from "./chartData";
import { BarChart } from "./ChartBars";
import { recordsText } from "./ChartParts";
import { TimeChart } from "./ChartTime";
import { formatKey, formatReceived, formatValue } from "./format";
import { fieldLabel } from "./reportModel";
import { useReportRun } from "./useReportRun";

// What the preview needs to name and draw the result.
export interface PreviewView {
  title: string; // "Sum of amount by office"
  op: MeasureOp;
  group: Field | null;
  bucket: Bucket | null; // set when the group is a time field
  chart: ChartKind;
  fields: Field[]; // the columns of the latest records
}

const time = { hour: "2-digit", minute: "2-digit", second: "2-digit", hourCycle: "h23" } as const;

// ReportPreview runs the report by itself and shows the headline, notes, chart, rows and latest records.
export function ReportPreview({ query, everyMs, view }: { query: string | null; everyMs: number; view: PreviewView }) {
  const { result, error, loading, updatedAt } = useReportRun(query, everyMs);

  if (query === null) {
    return (
      <section className="panel">
        <p className="hint">Finish the report to see a preview: an API, a field to show, and values for each filter.</p>
      </section>
    );
  }

  const items = result && view.group ? chartItems(result.rows, view.op, result.decimals, view.group, view.bucket) : [];
  const numberOnly = view.chart === "number";

  return (
    <div className="preview">
      <ErrorText message={error} />
      {result === null && !error && <p className="hint">Loading…</p>}
      {result && (
        <div className={loading ? "preview-body reloading" : "preview-body"} aria-busy={loading}>
          <section className="panel">
            <div className="headline">
              <span className="big">{formatValue(result.total.value, view.op, result.decimals)}</span>
              <span>{recordsText(result.total.count)}</span>
            </div>
            {result.total.count === 0 && <p className="hint">No records match this report.</p>}
            {result.excludedTagged > 0 && (
              <p className="hint">{result.excludedTagged} records left out because a used field is anonymized.</p>
            )}
            {result.skipped > 0 && <p className="hint">{result.skipped} records skipped: no usable value.</p>}
            {result.truncated && <p className="hint">Showing the first 500 groups.</p>}
          </section>

          {!numberOnly && (view.chart === "bar" || view.chart === "line") && !view.group && (
            <section className="panel">
              <p className="hint">Group the report by a field to see a chart.</p>
            </section>
          )}
          {!numberOnly && (view.chart === "bar" || view.chart === "line") && view.group && items.length > 0 && (
            <section className="panel">
              <div className="panel-head">
                <h2>{view.title}</h2>
              </div>
              {view.bucket ? (
                <TimeChart items={items} kind={view.chart === "line" ? "line" : "column"} title={view.title} />
              ) : (
                <BarChart items={items} title={view.title} />
              )}
            </section>
          )}

          {!numberOnly && view.group && items.length > 0 && (
            <section className="panel">
              <div className="scroll">
                <table>
                  <thead>
                    <tr>
                      <th>{fieldLabel(view.group)}</th>
                      <th>Value</th>
                      <th>Records</th>
                    </tr>
                  </thead>
                  <tbody>
                    {items.map((item, i) => (
                      <tr key={i}>
                        <td>{item.label}</td>
                        <td>{item.valueText}</td>
                        <td>{item.records}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </section>
          )}

          {!numberOnly && result.sample.length > 0 && (
            <section className="panel">
              <div className="panel-head">
                <h2>Latest matching records</h2>
              </div>
              <div className="scroll">
                <table>
                  <thead>
                    <tr>
                      <th>Received</th>
                      {view.fields.map((f) => (
                        <th key={f.name}>{f.name}</th>
                      ))}
                    </tr>
                  </thead>
                  <tbody>
                    {result.sample.map((s, i) => (
                      <tr key={i}>
                        <td>{formatReceived(s.receivedAt)}</td>
                        {view.fields.map((f) => {
                          const text = s.values[f.name];
                          let shown = "-";
                          if (text !== undefined) shown = f.type === "datetime" ? formatReceived(text) : formatKey(text, f);
                          return <td key={f.name}>{shown}</td>;
                        })}
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </section>
          )}
        </div>
      )}
      {updatedAt && <p className="hint">Updated {updatedAt.toLocaleTimeString([], time)}</p>}
    </div>
  );
}
