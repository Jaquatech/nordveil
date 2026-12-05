import type { Bucket, Field, MeasureOp, ReportRow } from "./api";
import { formatKey, formatValue } from "./format";

// Chart data and geometry. Pure: no React here.

export interface ChartItem {
  key: string;
  label: string;
  value: number | null; // null is a gap
  valueText: string;
  records: number;
}

const DAY = 24 * 60 * 60 * 1000;
const MAX_FILL = 500; // a time range with more empty buckets than this is shown as received

// stepTime moves a UTC day number one bucket on.
function stepTime(t: number, bucket: Bucket): number {
  const d = new Date(t);
  switch (bucket) {
    case "day":
      return t + DAY;
    case "week":
      return t + 7 * DAY;
    case "month":
      return Date.UTC(d.getUTCFullYear(), d.getUTCMonth() + 1, 1);
    default:
      return Date.UTC(d.getUTCFullYear() + 1, 0, 1);
  }
}

// fillTimeline adds the missing buckets between the first and last key. Counts and sums get 0; other measures get a gap.
export function fillTimeline(rows: ReportRow[], bucket: Bucket, zeroFill: boolean): ReportRow[] {
  if (rows.length === 0) return rows;
  const keys = rows.map((r) => r.key).sort();
  const start = Date.parse(`${keys[0]}T00:00:00Z`);
  const end = Date.parse(`${keys[keys.length - 1]}T00:00:00Z`);
  if (Number.isNaN(start) || Number.isNaN(end)) return rows;
  const byKey = new Map(rows.map((r) => [r.key, r]));
  const out: ReportRow[] = [];
  for (let t = start; t <= end; t = stepTime(t, bucket)) {
    const key = new Date(t).toISOString().slice(0, 10);
    out.push(byKey.get(key) ?? { key, value: zeroFill ? "0" : null, count: 0 });
    if (out.length > MAX_FILL) return rows;
  }
  return out;
}

// chartItems prepares the rows of a report for drawing and for the table.
export function chartItems(
  rows: ReportRow[],
  op: MeasureOp,
  decimals: number | null,
  group: Field | null,
  bucket: Bucket | null,
): ChartItem[] {
  const filled = bucket ? fillTimeline(rows, bucket, op === "count" || op === "sum") : rows;
  return filled.map((r) => ({
    key: r.key,
    label: group ? formatKey(r.key, group) : "",
    value: r.value === null ? null : Number(r.value),
    valueText: formatValue(r.value, op, decimals),
    records: r.count,
  }));
}

// niceScale returns a domain that includes min and max, with few round ticks.
export function niceScale(min: number, max: number, count: number): { lo: number; hi: number; ticks: number[] } {
  let lo = Math.min(0, min);
  let hi = Math.max(0, max);
  if (hi === lo) hi = lo + 1;
  const raw = (hi - lo) / count;
  const mag = Math.pow(10, Math.floor(Math.log10(raw)));
  const norm = raw / mag;
  const step = (norm <= 1 ? 1 : norm <= 2 ? 2 : norm <= 5 ? 5 : 10) * mag;
  const first = Math.floor(lo / step);
  const last = Math.ceil(hi / step);
  const ticks: number[] = [];
  for (let i = first; i <= last; i++) ticks.push(Number((i * step).toPrecision(12)));
  return { lo: ticks[0], hi: ticks[ticks.length - 1], ticks };
}

// linear maps a value in [lo, hi] to a position in [a, b].
export function linear(v: number, lo: number, hi: number, a: number, b: number): number {
  return a + ((v - lo) / (hi - lo)) * (b - a);
}

// barPath is a horizontal bar from the baseline x0 to x1 at height h from y. Only the data end is rounded.
export function barPath(x0: number, x1: number, y: number, h: number): string {
  const r = Math.min(4, Math.abs(x1 - x0) / 2, h / 2);
  const y1 = y + h;
  if (x1 >= x0) {
    return `M${x0},${y} H${x1 - r} A${r},${r} 0 0 1 ${x1},${y + r} V${y1 - r} A${r},${r} 0 0 1 ${x1 - r},${y1} H${x0} Z`;
  }
  return `M${x0},${y} H${x1 + r} A${r},${r} 0 0 0 ${x1},${y + r} V${y1 - r} A${r},${r} 0 0 0 ${x1 + r},${y1} H${x0} Z`;
}

// columnPath is a vertical bar from the baseline y0 to y1 between x0 and x1. Only the data end is rounded.
export function columnPath(x0: number, x1: number, y0: number, y1: number): string {
  const r = Math.min(4, (x1 - x0) / 2, Math.abs(y1 - y0));
  if (y1 <= y0) {
    return `M${x0},${y0} V${y1 + r} A${r},${r} 0 0 1 ${x0 + r},${y1} H${x1 - r} A${r},${r} 0 0 1 ${x1},${y1 + r} V${y0} Z`;
  }
  return `M${x0},${y0} V${y1 - r} A${r},${r} 0 0 0 ${x0 + r},${y1} H${x1 - r} A${r},${r} 0 0 0 ${x1},${y1 - r} V${y0} Z`;
}
