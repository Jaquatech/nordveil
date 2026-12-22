import type { Api, Bucket, ChartKind, Field, FieldType, FilterOp, MeasureOp, RangeUnit, ReportDef } from "./api";

// The report form and the rules that turn it into a report definition. Pure: no React here.

export const RECEIVED = "$received";

// MAX_LAST is the most units a "last N" range counts. core refuses more.
export const MAX_LAST = 10000;

// RANGE_UNITS are the units of a "last N" range.
export const RANGE_UNITS: { value: RangeUnit; label: string }[] = [
  { value: "minute", label: "minutes" },
  { value: "hour", label: "hours" },
  { value: "day", label: "days" },
  { value: "week", label: "weeks" },
  { value: "month", label: "months" },
];

// RangeMode is how a report's date range is chosen: fixed dates, the last N units, or the dashboard's range.
export type RangeMode = "fixed" | "last" | "follow";

export interface FilterRow {
  id: number;
  field: string;
  op: FilterOp;
  value: string; // as typed: datetime-local for datetime fields, comma separated for "is one of"
}

export interface Form {
  name: string;
  api: string;
  menuGroup: string; // "" for API default
  op: MeasureOp;
  measure: string; // "" for count
  group: string; // "" for none
  bucket: Bucket;
  filters: FilterRow[];
  range: string; // "" for no date range
  mode: RangeMode;
  from: string; // datetime-local, fixed mode
  to: string; // datetime-local, fixed mode
  lastN: string; // as typed, last mode
  lastUnit: RangeUnit;
  chart: ChartKind;
}

let rowIds = 0;

export function isNumberType(type: FieldType): boolean {
  return type === "number" || type === "integer" || type === "decimal";
}

export function fieldLabel(field: Field): string {
  return field.name === RECEIVED ? "Received time" : field.name;
}

// reportFields lists the fields a report of this API may use: the received time, then the reportable fields.
// It is empty of real fields for an API that is not released.
export function reportFields(api: Api | undefined): Field[] {
  const released = api?.releasedFields ?? [];
  const received: Field = { name: RECEIVED, type: "datetime", required: false, reportable: true };
  return [received, ...released.filter((f) => f.reportable)];
}

export function findField(fields: Field[], name: string): Field | undefined {
  return fields.find((f) => f.name === name);
}

export function isTimeField(field: Field | undefined): boolean {
  return field?.type === "datetime";
}

// filterOps is what a filter on this type may do. The server refuses the rest.
export function filterOps(type: FieldType): { value: FilterOp; label: string }[] {
  const is = { value: "eq" as const, label: "is" };
  const isNot = { value: "ne" as const, label: "is not" };
  const oneOf = { value: "in" as const, label: "is one of" };
  const atLeast = { value: "gte" as const, label: "at least" };
  const atMost = { value: "lte" as const, label: "at most" };
  switch (type) {
    case "datetime":
      return [atLeast, atMost];
    case "boolean":
      return [is, isNot];
    case "string":
      return [is, isNot, oneOf];
    default:
      return [is, isNot, oneOf, atLeast, atMost];
  }
}

export function newFilter(field: Field | undefined): FilterRow {
  const type = field?.type ?? "string";
  rowIds += 1;
  return {
    id: rowIds,
    field: field?.name ?? "",
    op: filterOps(type)[0].value,
    value: type === "boolean" ? "true" : "",
  };
}

// changeFilterField resets a filter row when its field changes, since the operators depend on the type.
export function changeFilterField(row: FilterRow, field: Field | undefined): FilterRow {
  const fresh = newFilter(field);
  return { ...fresh, id: row.id };
}

export function chartOptions(timeGroup: boolean): { value: ChartKind; label: string }[] {
  const bar = { value: "bar" as const, label: "Bar" };
  const line = { value: "line" as const, label: "Line" };
  const donut = { value: "donut" as const, label: "Donut" };
  const table = { value: "table" as const, label: "Table" };
  const number = { value: "number" as const, label: "Number" };
  return timeGroup ? [bar, line, table, number] : [bar, donut, table, number];
}

// chartFor keeps the chart valid for the grouping: a line needs a time grouping, a donut needs a category grouping.
function chartFor(chart: ChartKind, timeGroup: boolean): ChartKind {
  if (chart === "line" && !timeGroup) return "bar";
  if (chart === "donut" && timeGroup) return "bar";
  return chart;
}

// effectiveChart is the chart the form shows and sends.
export function effectiveChart(form: Form, fields: Field[]): ChartKind {
  return chartFor(form.chart, isTimeField(findField(fields, form.group)));
}

// newForm is a new report: the first released API, a count, grouped by its first reportable text field.
export function newForm(apis: Api[]): Form {
  const first = apis.find((a) => a.releasedFields !== null);
  return forApi(
    {
      name: "",
      api: "",
      menuGroup: "",
      op: "count",
      measure: "",
      group: "",
      bucket: "day",
      filters: [],
      range: "",
      mode: "fixed",
      from: "",
      to: "",
      lastN: "7",
      lastUnit: "day",
      chart: "bar",
    },
    apis,
    first?.slug ?? "",
  );
}

// forApi switches the report to another API and resets what depends on the fields: measure, group, filters, range.
export function forApi(form: Form, apis: Api[], slug: string): Form {
  const fields = reportFields(apis.find((a) => a.slug === slug));
  const firstText = fields.find((f) => f.type === "string")?.name ?? "";
  return {
    ...form,
    api: slug,
    op: "count",
    measure: "",
    group: firstText,
    bucket: "day",
    filters: [],
    range: "",
    mode: "fixed",
    from: "",
    to: "",
    lastN: "7",
    lastUnit: "day",
    chart: chartFor(form.chart, isTimeField(findField(fields, firstText))),
  };
}

// valueText is the text of a filter value as the form holds it.
function valueText(f: { op: FilterOp; values: string[] }, field: Field | undefined): string {
  if (f.op === "in") return f.values.join(", ");
  const v = f.values[0] ?? "";
  return field?.type === "datetime" ? toLocalInput(v) : v;
}

// rangeMode is the mode a saved range was made in. A range with no mode reads as fixed.
function rangeMode(range: ReportDef["range"]): RangeMode {
  if (range?.follow) return "follow";
  if (range?.last) return "last";
  return "fixed";
}

// formFromDef reads a saved definition back into the form.
export function formFromDef(name: string, def: ReportDef, fields: Field[]): Form {
  const group = def.groupBy?.field ?? "";
  return {
    name,
    api: def.api,
    menuGroup: def.group ?? "",
    op: def.measure.op,
    measure: def.measure.field,
    group,
    bucket: def.groupBy?.bucket ?? "day",
    filters: def.filters.map((f) => {
      rowIds += 1;
      return { id: rowIds, field: f.field, op: f.op, value: valueText(f, findField(fields, f.field)) };
    }),
    range: def.range?.field ?? "",
    mode: rangeMode(def.range),
    from: toLocalInput(def.range?.from ?? ""),
    to: toLocalInput(def.range?.to ?? ""),
    lastN: String(def.range?.last?.n ?? 7),
    lastUnit: def.range?.last?.unit ?? "day",
    chart: chartFor(def.chart, isTimeField(findField(fields, group))),
  };
}

// filterValues is the list of values a filter row sends. An empty list means the row is not used yet.
function filterValues(row: FilterRow, field: Field): string[] {
  if (row.op === "in") {
    return row.value
      .split(",")
      .map((v) => v.trim())
      .filter((v) => v !== "");
  }
  if (row.value === "") return [];
  if (field.type === "datetime") {
    const t = toRFC3339(row.value);
    return t === null ? [] : [t];
  }
  return [row.value];
}

// buildDef turns the form into a report definition. It returns null while the form is incomplete, so nothing
// is run or saved. Filter rows with no value are left out.
export function buildDef(form: Form, fields: Field[]): ReportDef | null {
  if (!form.api) return null;
  if (form.op !== "count" && !form.measure) return null;

  const filters: ReportDef["filters"] = [];
  for (const row of form.filters) {
    const field = findField(fields, row.field);
    if (!field) return null;
    const values = filterValues(row, field);
    if (values.length > 0) filters.push({ field: row.field, op: row.op, values });
  }

  let groupBy: ReportDef["groupBy"] = null;
  if (form.group) {
    const field = findField(fields, form.group);
    if (!field) return null;
    groupBy = isTimeField(field) ? { field: field.name, bucket: form.bucket } : { field: field.name };
  }

  let range: ReportDef["range"] = null;
  if (form.range && form.mode === "follow") {
    range = { field: form.range, follow: true };
  } else if (form.range && form.mode === "last") {
    const n = Number(form.lastN);
    if (!Number.isInteger(n) || n < 1 || n > MAX_LAST) return null;
    range = { field: form.range, last: { n, unit: form.lastUnit } };
  } else if (form.range) {
    const from = toRFC3339(form.from);
    const to = toRFC3339(form.to);
    if (from !== null || to !== null) range = { field: form.range, from, to };
  }

  const menuGroup = form.menuGroup.trim();
  return {
    api: form.api,
    ...(menuGroup ? { group: menuGroup } : {}),
    tz: Intl.DateTimeFormat().resolvedOptions().timeZone,
    measure: { op: form.op, field: form.op === "count" ? "" : form.measure },
    groupBy,
    filters,
    range,
    chart: chartFor(form.chart, isTimeField(findField(fields, form.group))),
  };
}

const pad = (n: number) => String(n).padStart(2, "0");

// toRFC3339 turns a datetime-local value into RFC 3339 with the local offset. It returns null when it is not a time.
export function toRFC3339(local: string): string | null {
  const m = /^(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2})(?::(\d{2}))?$/.exec(local);
  if (!m) return null;
  const [, y, mo, d, h, mi, s = "00"] = m;
  const date = new Date(Number(y), Number(mo) - 1, Number(d), Number(h), Number(mi), Number(s));
  if (Number.isNaN(date.getTime())) return null;
  const offset = -date.getTimezoneOffset();
  const sign = offset >= 0 ? "+" : "-";
  const abs = Math.abs(offset);
  return `${y}-${mo}-${d}T${h}:${mi}:${s}${sign}${pad(Math.floor(abs / 60))}:${pad(abs % 60)}`;
}

// toLocalInput turns an RFC 3339 time into a datetime-local value in local time. Empty or bad input is "".
export function toLocalInput(iso: string): string {
  if (iso === "") return "";
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return "";
  const base = `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}T${pad(date.getHours())}:${pad(date.getMinutes())}`;
  return date.getSeconds() === 0 ? base : `${base}:${pad(date.getSeconds())}`;
}
