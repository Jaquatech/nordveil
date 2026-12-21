import type { Api, Bucket, ChartKind, Field, MeasureOp, ReportDef, ReportResult } from "./api";
import { chartItems, type ChartItem } from "./chartData";
import { BarChart } from "./ChartBars";
import { DonutChart } from "./ChartDonut";
import { recordsText } from "./ChartParts";
import { TimeChart } from "./ChartTime";
import { formatKey, formatReceived, formatValue } from "./format";
import { fieldLabel, findField, isTimeField, RECEIVED, reportFields } from "./reportModel";

// The parts of a report's result that the report maker and the dashboard tiles both show.

// What the output needs to name and draw the result.
export interface PreviewView {
  title: string; // "Sum of amount by office"
  op: MeasureOp;
  group: Field | null;
  bucket: Bucket | null; // set when the group is a time field
  chart: ChartKind;
  fields: Field[]; // the columns of the latest records
}

// viewItems prepares the groups of a result for the chart and the table. Without a group there are none.
export function viewItems(result: ReportResult, view: PreviewView): ChartItem[] {
  return view.group ? chartItems(result.rows, view.op, result.decimals, view.group, view.bucket) : [];
}

// savedView draws a saved report as it is saved: its name as the title, its own measure, group and chart.
export function savedView(name: string, definition: ReportDef, apis: Api[]): PreviewView {
  const fields = reportFields(apis.find((a) => a.slug === definition.api));
  const groupBy = definition.groupBy;
  const group = groupBy ? (findField(fields, groupBy.field) ?? null) : null;
  return {
    title: name,
    op: definition.measure.op,
    group,
    bucket: group && isTimeField(group) ? (groupBy?.bucket ?? null) : null,
    chart: definition.chart,
    fields: fields.filter((f) => f.name !== RECEIVED),
  };
}

// Headline is the big total with its record count.
export function Headline({ result, op }: { result: ReportResult; op: MeasureOp }) {
  return (
    <div className="headline">
      <span className="big">{formatValue(result.total.value, op, result.decimals)}</span>
      <span>{recordsText(result.total.count)}</span>
    </div>
  );
}

// Notes are the small-text remarks about what was left out or cut.
export function Notes({ result }: { result: ReportResult }) {
  return (
    <>
      {result.total.count === 0 && <p className="hint">No records match this report.</p>}
      {result.excludedTagged > 0 && (
        <p className="hint">{result.excludedTagged} records left out because a used field is anonymized.</p>
      )}
      {result.skipped > 0 && <p className="hint">{result.skipped} records skipped: no usable value.</p>}
      {result.truncated && <p className="hint">Showing the first 500 groups.</p>}
    </>
  );
}

// GroupChart draws the groups as bars, a donut, or columns/a line over time when the group is a time bucket.
export function GroupChart({
  items,
  kind,
  bucket,
  title,
  totalText,
  op,
  decimals,
}: {
  items: ChartItem[];
  kind: "bar" | "line" | "donut";
  bucket: Bucket | null;
  title: string;
  totalText?: string;
  op?: MeasureOp;
  decimals?: number | null;
}) {
  if (kind === "donut") {
    return (
      <DonutChart
        items={items}
        totalText={totalText ?? "-"}
        op={op ?? "count"}
        decimals={decimals ?? null}
        title={title}
      />
    );
  }
  return bucket ? (
    <TimeChart items={items} kind={kind === "line" ? "line" : "column"} title={title} />
  ) : (
    <BarChart items={items} title={title} />
  );
}

// GroupTable lists the groups. limit shows only the first rows and says how many there are.
export function GroupTable({ group, items, limit }: { group: Field; items: ChartItem[]; limit?: number }) {
  const shown = limit === undefined ? items : items.slice(0, limit);
  return (
    <>
      <div className="scroll">
        <table>
          <thead>
            <tr>
              <th>{fieldLabel(group)}</th>
              <th>Value</th>
              <th>Records</th>
            </tr>
          </thead>
          <tbody>
            {shown.map((item, i) => (
              <tr key={i}>
                <td>{item.label}</td>
                <td>{item.valueText}</td>
                <td>{item.records}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      {shown.length < items.length && (
        <p className="hint">
          Showing {shown.length} of {items.length} rows.
        </p>
      )}
    </>
  );
}

// SampleTable lists the latest matching records, with the usable fields as columns.
export function SampleTable({
  sample,
  fields,
  limit,
}: {
  sample: ReportResult["sample"];
  fields: Field[];
  limit?: number;
}) {
  const shown = limit === undefined ? sample : sample.slice(0, limit);
  return (
    <>
      <div className="scroll">
        <table>
          <thead>
            <tr>
              <th>Received</th>
              {fields.map((f) => (
                <th key={f.name}>{f.name}</th>
              ))}
            </tr>
          </thead>
          <tbody>
            {shown.map((s, i) => (
              <tr key={i}>
                <td>{formatReceived(s.receivedAt)}</td>
                {fields.map((f) => {
                  const text = s.values[f.name];
                  let shownText = "-";
                  if (text !== undefined) shownText = f.type === "datetime" ? formatReceived(text) : formatKey(text, f);
                  return <td key={f.name}>{shownText}</td>;
                })}
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      {shown.length < sample.length && (
        <p className="hint">
          Showing {shown.length} of {sample.length} records.
        </p>
      )}
    </>
  );
}
