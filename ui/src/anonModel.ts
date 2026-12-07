import type {
  Api,
  AnonBucketName,
  AnonBucketRow,
  AnonCounts,
  AnonDef,
  AnonRange,
  AnonResult,
  AnonStatus,
  Field,
  RangeUnit,
} from "./api";
import { MAX_EXPECT } from "./hysModel";
import { MAX_LAST, toLocalInput, toRFC3339 } from "./reportModel";

// The anonymization check: statuses, percentages, chart math, and the form that becomes a definition.
// Pure: no React here.

export const MAX_FIELDS = 20; // the server refuses more

export interface StatusInfo {
  key: AnonStatus;
  label: string;
  meaning: string;
  color: string;
}

// STACK_ORDER is the order of the statuses in a column, bottom to top, and in the legend.
export const STATUSES: StatusInfo[] = [
  { key: "ok", label: "Anonymized", meaning: "only placeholder tags", color: "#2fa37a" },
  { key: "partial", label: "Partly anonymized", meaning: "a tag and other text", color: "#e0a21b" },
  { key: "failed", label: "Not anonymized", meaning: "no tag", color: "#c9364d" },
  { key: "missing", label: "Fields missing", meaning: "absent, null or empty", color: "#9aa7bd" },
];

// MESSAGE_TABS is the order of the status tabs of the message list.
export const MESSAGE_TABS: AnonStatus[] = ["failed", "partial", "missing", "ok"];

export const RECORD_RULE =
  "A message counts as Fields missing when every chosen field is missing; Not anonymized when any chosen field " +
  "has no tag; Partly anonymized when a field has a tag and other text or a field is missing; otherwise Anonymized.";

export function statusInfo(key: AnonStatus): StatusInfo {
  return STATUSES.find((s) => s.key === key)!;
}

export function sumCounts(c: AnonCounts): number {
  return c.ok + c.partial + c.failed + c.missing;
}

// pct is part as a percent of whole; 0 when there is no whole.
export function pct(part: number, whole: number): number {
  return whole > 0 ? (part / whole) * 100 : 0;
}

// formatPercent shows a percent with one decimal.
export function formatPercent(value: number): string {
  return `${value.toFixed(1)}%`;
}

// formatDiff shows a difference in percentage points with a sign: "+1.2 pp", "-0.4 pp", "0.0 pp".
export function formatDiff(diff: number): string {
  const text = Math.abs(diff).toFixed(1);
  if (Number(text) === 0) return "0.0 pp";
  return `${diff > 0 ? "+" : "-"}${text} pp`;
}

// Chart columns

const DAY_MS = 24 * 60 * 60 * 1000;
const MAX_COLUMNS = 1000;

export type FilledBucket = AnonBucketRow & { empty: boolean };

// nextLabel steps a bucket label (a wall time in the report's time zone) by one bucket. Labels are
// "YYYY-MM-DD HH:00" (hour), "YYYY-MM-DD" (day, week) or "YYYY-MM" (month).
export function nextLabel(label: string, bucket: AnonResult["bucket"]): string {
  const t = Date.parse(bucket === "hour" ? label.replace(" ", "T") + ":00Z" : bucket === "month" ? `${label}-01T00:00:00Z` : `${label}T00:00:00Z`);
  const d = new Date(t);
  switch (bucket) {
    case "hour":
      return new Date(t + 3600_000).toISOString().slice(0, 13).replace("T", " ") + ":00";
    case "day":
      return new Date(t + DAY_MS).toISOString().slice(0, 10);
    case "week":
      return new Date(t + 7 * DAY_MS).toISOString().slice(0, 10);
    default:
      return new Date(Date.UTC(d.getUTCFullYear(), d.getUTCMonth() + 1, 1)).toISOString().slice(0, 7);
  }
}

const NO_COUNTS: AnonCounts = { ok: 0, partial: 0, failed: 0, missing: 0 };

// fillBuckets adds an empty column for every bucket without records between the first and the last. It steps the
// labels, which are wall times, so a clock change does not shift it. Too many columns: the series as it is.
export function fillBuckets(series: AnonBucketRow[], bucket: AnonResult["bucket"]): FilledBucket[] {
  const real: FilledBucket[] = series.map((b) => ({ ...b, empty: false }));
  if (real.length < 2) return real;
  const byLabel = new Map<string, FilledBucket[]>();
  for (const b of real) byLabel.set(b.label, [...(byLabel.get(b.label) ?? []), b]);
  const out: FilledBucket[] = [];
  const last = real[real.length - 1].label;
  let label = real[0].label;
  for (let n = 0; n <= MAX_COLUMNS; n++) {
    const found = byLabel.get(label);
    out.push(
      ...(found ?? [{ from: "", to: "", label, total: 0, records: NO_COUNTS, fields: {}, empty: true }]),
    );
    if (label === last) return out;
    const next = nextLabel(label, bucket);
    if (next === label || next > last) return out;
    label = next;
  }
  return real;
}

// countsOf is the counts of a column: all selected fields (the record statuses), or one field.
export function countsOf(b: AnonBucketRow, field: string | null): AnonCounts {
  if (field === null) return b.records;
  return b.fields[field] ?? NO_COUNTS;
}

export interface Segment {
  status: AnonStatus;
  value: number; // count, or percent of the column
  y0: number; // pixel row of the segment's bottom edge
  y1: number; // pixel row of its top edge
  round: boolean; // the top segment only: rounded top
}

// stackSegments lays out one column bottom to top in STATUSES order. y maps a value to a pixel row. A gap of
// gap pixels separates stacked segments; only the top segment is rounded. Empty statuses have no segment.
export function stackSegments(
  counts: AnonCounts,
  mode: "count" | "percent",
  y: (v: number) => number,
  gap = 2,
): Segment[] {
  const total = sumCounts(counts);
  const out: Segment[] = [];
  let base = 0;
  for (const s of STATUSES) {
    const n = counts[s.key];
    if (n === 0) continue;
    const value = mode === "percent" ? pct(n, total) : n;
    const top = base + value;
    const y1 = y(top);
    let y0 = y(base) - (out.length > 0 ? gap : 0);
    if (y0 - y1 < 1) y0 = y1 + 1;
    out.push({ status: s.key, value, y0, y1, round: false });
    base = top;
  }
  if (out.length > 0) out[out.length - 1].round = true;
  return out;
}

// maxTotal is the tallest column, for the count scale.
export function maxTotal(items: FilledBucket[], field: string | null): number {
  return items.reduce((m, b) => Math.max(m, sumCounts(countsOf(b, field))), 0);
}

// Message list filter

export interface MessageFilter {
  status: AnonStatus;
  field: string | null;
  bucket: AnonBucketRow | null; // a clicked column
}

// filterCounts are the counts the status tabs show for the current field and column.
export function filterCounts(result: AnonResult, field: string | null, bucket: AnonBucketRow | null): AnonCounts {
  if (bucket) return countsOf(bucket, field);
  if (field === null) return result.records;
  return result.fields.find((f) => f.name === field) ?? NO_COUNTS;
}

// bucketName is the chip text of a clicked column: "Day 2026-12-01".
export function bucketName(bucket: AnonResult["bucket"], label: string): string {
  return `${bucket[0].toUpperCase()}${bucket.slice(1)} ${label}`;
}

// The form

export type RangeMode = "all" | "last" | "between";

// RangeFields are the date range and grouping part of a form; the data quality check shares it.
export interface RangeFields {
  mode: RangeMode;
  lastN: string;
  unit: RangeUnit;
  from: string; // datetime-local
  to: string;
  bucket: AnonBucketName;
}

export interface AnonForm extends RangeFields {
  api: string;
  fields: string[];
  expect: Record<string, string[]>; // per chosen field the expected tag types; no entry is any
}

export const BUCKET_CHOICES: { value: AnonBucketName; label: string }[] = [
  { value: "auto", label: "Auto" },
  { value: "hour", label: "Hour" },
  { value: "day", label: "Day" },
  { value: "week", label: "Week" },
  { value: "month", label: "Month" },
];

export function releasedApis(apis: Api[]): Api[] {
  return apis.filter((a) => a.releasedFields !== null);
}

// declaredFields are the fields a check may choose: the released schema, fields that are not reportable first
// (those are the ones that hold personal data and are meant to be anonymized).
export function declaredFields(api: Api | undefined): Field[] {
  const fields = api?.releasedFields ?? [];
  return [...fields.filter((f) => !f.reportable), ...fields.filter((f) => f.reportable)];
}

// preselectedFields are the fields a new check starts with: those that are not reportable.
export function preselectedFields(api: Api | undefined): string[] {
  return declaredFields(api)
    .filter((f) => !f.reportable)
    .map((f) => f.name)
    .slice(0, MAX_FIELDS);
}

export function newAnonForm(apis: Api[]): AnonForm {
  const api = releasedApis(apis)[0];
  return { api: api?.slug ?? "", fields: preselectedFields(api), mode: "all", lastN: "7", unit: "day", from: "", to: "", bucket: "auto", expect: {} };
}

// expectOf keeps the expected tag types of the chosen fields that have some, each list within the limit.
function expectOf(form: AnonForm): Record<string, string[]> | null {
  const out: Record<string, string[]> = {};
  for (const name of form.fields) {
    const labels = form.expect[name] ?? [];
    if (labels.length > MAX_EXPECT) return null;
    if (labels.length > 0) out[name] = labels;
  }
  return out;
}

export function browserZone(): string {
  return Intl.DateTimeFormat().resolvedOptions().timeZone || "UTC";
}

// buildRange turns the range of a form into a definition range (null is all time), or undefined while the form is
// not complete.
export function buildRange(form: RangeFields): AnonRange | null | undefined {
  if (form.mode === "last") {
    const n = Number(form.lastN);
    if (!Number.isInteger(n) || n < 1 || n > MAX_LAST) return undefined;
    return { last: { n, unit: form.unit } };
  }
  if (form.mode === "between") {
    const from = form.from === "" ? null : toRFC3339(form.from);
    const to = form.to === "" ? null : toRFC3339(form.to);
    if ((form.from !== "" && from === null) || (form.to !== "" && to === null)) return undefined;
    if (from === null && to === null) return undefined;
    if (from !== null && to !== null && Date.parse(from) > Date.parse(to)) return undefined;
    return { from, to };
  }
  return null;
}

// rangeFields fills the range part of a form from a saved or resolved range.
export function rangeFields(rg: AnonRange | null): Omit<RangeFields, "bucket"> {
  const form: Omit<RangeFields, "bucket"> = { mode: "all", lastN: "7", unit: "day", from: "", to: "" };
  if (rg?.last) return { ...form, mode: "last", lastN: String(rg.last.n), unit: rg.last.unit };
  if (rg && (rg.from || rg.to)) {
    return { ...form, mode: "between", from: rg.from ? toLocalInput(rg.from) : "", to: rg.to ? toLocalInput(rg.to) : "" };
  }
  return form;
}

// buildAnonDef turns the form into a definition, or null while the form is not complete.
export function buildAnonDef(form: AnonForm): AnonDef | null {
  if (form.api === "" || form.fields.length < 1 || form.fields.length > MAX_FIELDS) return null;
  const def: AnonDef = { api: form.api, fields: form.fields, range: null, bucket: form.bucket, tz: browserZone() };
  const expect = expectOf(form);
  if (expect === null) return null;
  if (Object.keys(expect).length > 0) def.expect = expect;
  const range = buildRange(form);
  if (range === undefined) return null;
  def.range = range;
  return def;
}

// formFromDef fills the form from a saved or resolved definition.
export function formFromAnonDef(def: AnonDef): AnonForm {
  return { api: def.api, fields: def.fields, ...rangeFields(def.range), bucket: def.bucket, expect: def.expect ?? {} };
}

// describeRange says a range in words.
export function describeRange(rg: AnonDef["range"]): string {
  if (!rg) return "all time";
  if (rg.last) return `the last ${rg.last.n} ${rg.last.unit}${rg.last.n === 1 ? "" : "s"}`;
  const show = (iso: string) => new Date(iso).toLocaleString();
  if (rg.from && rg.to) return `${show(rg.from)} to ${show(rg.to)}`;
  if (rg.from) return `since ${show(rg.from)}`;
  if (rg.to) return `until ${show(rg.to)}`;
  return "all time";
}

// describeDef says a definition in words.
export function describeDef(def: AnonDef): string {
  const noun = def.fields.length === 1 ? "field" : "fields";
  return `${def.fields.length} ${noun} (${def.fields.join(", ")}) of ${def.api}, ${describeRange(def.range)}`;
}

// Handing a definition to the editor across a route change. Kept in memory only, and taken once.
interface Handoff {
  def?: AnonDef;
  run?: boolean;
}

let handoff: Handoff | null = null;

export function setHandoff(h: Handoff): void {
  handoff = h;
}

export function takeHandoff(): Handoff | null {
  const h = handoff;
  handoff = null;
  return h;
}
