import type { Api, Bucket, Field, FilterOp, MeasureOp, RangeUnit } from "./api";
import { Toggle } from "./common";
import { GroupField } from "./GroupField";
import {
  changeFilterField,
  chartOptions,
  effectiveChart,
  fieldLabel,
  filterOps,
  findField,
  forApi,
  type Form,
  type FilterRow,
  isNumberType,
  isTimeField,
  MAX_LAST,
  newFilter,
  RANGE_UNITS,
  type RangeMode,
} from "./reportModel";

// The controls of the report editor: what to show, how to group and filter, and the refresh setting.

const MAX_FILTERS = 10; // the server refuses more

const EVERY = [
  { ms: 5_000, label: "5 seconds" },
  { ms: 30_000, label: "30 seconds" },
  { ms: 60_000, label: "1 minute" },
  { ms: 300_000, label: "5 minutes" },
];

const BUCKETS: { value: Bucket; label: string }[] = [
  { value: "day", label: "day" },
  { value: "week", label: "week" },
  { value: "month", label: "month" },
  { value: "year", label: "year" },
];

const OPS: { value: MeasureOp; label: string }[] = [
  { value: "count", label: "Count of records" },
  { value: "sum", label: "Sum" },
  { value: "avg", label: "Average" },
  { value: "min", label: "Minimum" },
  { value: "max", label: "Maximum" },
];

interface Option {
  value: string;
  label: string;
}

// fieldOptions lists fields. A current value that is no longer in the list stays visible, marked, so the form
// never shows a field that is not the one in use.
function fieldOptions(list: Field[], current: string): Option[] {
  const options = list.map((f) => ({ value: f.name, label: fieldLabel(f) }));
  if (current && !list.some((f) => f.name === current)) {
    options.push({ value: current, label: `${current} (not available now)` });
  }
  return options;
}

// inputKind is the input a filter value needs for its field and operator.
function inputKind(field: Field | undefined, op: FilterOp): "boolean" | "datetime" | "number" | "text" {
  if (op === "in" || !field) return "text";
  if (field.type === "boolean") return "boolean";
  if (field.type === "datetime") return "datetime";
  if (isNumberType(field.type)) return "number";
  return "text";
}

export function ReportControls({
  form,
  apis,
  fields,
  groups,
  auto,
  everyMs,
  onChange,
  onAuto,
  onEvery,
}: {
  form: Form;
  apis: Api[];
  fields: Field[];
  groups: string[];
  auto: boolean;
  everyMs: number;
  onChange: (next: Form) => void;
  onAuto: (on: boolean) => void;
  onEvery: (ms: number) => void;
}) {
  const released = apis.filter((a) => a.releasedFields !== null);
  const apiOptions: Option[] = released.map((a) => ({ value: a.slug, label: a.name }));
  if (form.api && !released.some((a) => a.slug === form.api)) {
    apiOptions.push({ value: form.api, label: `${form.api} (not released)` });
  }

  const measureFields = fields.filter((f) => isNumberType(f.type));
  const rangeFields = fields.filter((f) => isTimeField(f));
  const group = findField(fields, form.group);
  const timeGroup = isTimeField(group);
  const chart = effectiveChart(form, fields);

  const setRow = (id: number, row: FilterRow) =>
    onChange({ ...form, filters: form.filters.map((r) => (r.id === id ? row : r)) });

  return (
    <div className="stack">
      <label className="field">
        <span>Report name</span>
        <input value={form.name} maxLength={100} onChange={(e) => onChange({ ...form, name: e.target.value })} />
      </label>

      <div className="field">
        <span>Data from</span>
        {apiOptions.length === 0 ? (
          <p className="hint">
            No released APIs yet. <a href="#/apis">Release an API</a> to report on it.
          </p>
        ) : (
          <select value={form.api} onChange={(e) => onChange(forApi(form, apis, e.target.value))}>
            {apiOptions.map((o) => (
              <option key={o.value} value={o.value}>
                {o.label}
              </option>
            ))}
          </select>
        )}
      </div>

      <GroupField
        value={form.menuGroup}
        defaultLabel={`Default (${apis.find((a) => a.slug === form.api)?.name || form.api || "API"})`}
        groups={groups}
        onChange={(menuGroup) => onChange({ ...form, menuGroup })}
      />

      <label className="field">
        <span>Show</span>
        <select
          value={form.op}
          onChange={(e) => {
            const op = e.target.value as MeasureOp;
            const measure = op === "count" ? "" : form.measure || measureFields[0]?.name || "";
            onChange({ ...form, op, measure });
          }}
        >
          {OPS.map((o) => (
            <option key={o.value} value={o.value}>
              {o.label}
            </option>
          ))}
        </select>
      </label>

      {form.op !== "count" && (
        <label className="field">
          <span>Field</span>
          <select value={form.measure} onChange={(e) => onChange({ ...form, measure: e.target.value })}>
            {form.measure === "" && <option value="">Choose a field</option>}
            {fieldOptions(measureFields, form.measure).map((o) => (
              <option key={o.value} value={o.value}>
                {o.label}
              </option>
            ))}
          </select>
          {measureFields.length === 0 && <p className="hint">This API has no number fields to add up.</p>}
        </label>
      )}

      <label className="field">
        <span>Group by</span>
        <select value={form.group} onChange={(e) => onChange({ ...form, group: e.target.value })}>
          <option value="">None</option>
          {fieldOptions(fields, form.group).map((o) => (
            <option key={o.value} value={o.value}>
              {o.label}
            </option>
          ))}
        </select>
      </label>

      {timeGroup && (
        <label className="field">
          <span>Per</span>
          <select value={form.bucket} onChange={(e) => onChange({ ...form, bucket: e.target.value as Bucket })}>
            {BUCKETS.map((b) => (
              <option key={b.value} value={b.value}>
                {b.label}
              </option>
            ))}
          </select>
        </label>
      )}

      <div className="field">
        <span>Filters</span>
        {form.filters.map((row) => {
          const rf = findField(fields, row.field);
          const ops = filterOps(rf?.type ?? "string");
          const kind = inputKind(rf, row.op);
          return (
            <div className="filter-row" key={row.id}>
              <select
                aria-label="Filter field"
                value={row.field}
                onChange={(e) => setRow(row.id, changeFilterField(row, findField(fields, e.target.value)))}
              >
                {fieldOptions(fields, row.field).map((o) => (
                  <option key={o.value} value={o.value}>
                    {o.label}
                  </option>
                ))}
              </select>
              <select
                aria-label="Filter operator"
                value={row.op}
                onChange={(e) => {
                  const op = e.target.value as FilterOp;
                  // Switching to or from "is one of" changes the value's shape, so the value starts again.
                  const value = (row.op === "in") !== (op === "in") ? "" : row.value;
                  setRow(row.id, { ...row, op, value });
                }}
              >
                {ops.map((o) => (
                  <option key={o.value} value={o.value}>
                    {o.label}
                  </option>
                ))}
              </select>
              {kind === "boolean" ? (
                <select aria-label="Filter value" value={row.value} onChange={(e) => setRow(row.id, { ...row, value: e.target.value })}>
                  <option value="true">true</option>
                  <option value="false">false</option>
                </select>
              ) : (
                <input
                  aria-label="Filter value"
                  type={kind === "datetime" ? "datetime-local" : kind === "number" ? "number" : "text"}
                  step={kind === "number" ? "any" : undefined}
                  placeholder={row.op === "in" ? "a, b, c" : undefined}
                  value={row.value}
                  onChange={(e) => setRow(row.id, { ...row, value: e.target.value })}
                />
              )}
              <button
                className="btn quiet small"
                onClick={() => onChange({ ...form, filters: form.filters.filter((r) => r.id !== row.id) })}
              >
                Remove
              </button>
            </div>
          );
        })}
        <div>
          <button
            className="btn quiet small"
            disabled={form.filters.length >= MAX_FILTERS || fields.length === 0}
            onClick={() => onChange({ ...form, filters: [...form.filters, newFilter(fields[0])] })}
          >
            Add filter
          </button>
        </div>
      </div>

      <label className="field">
        <span>Date range</span>
        <select value={form.range} onChange={(e) => onChange({ ...form, range: e.target.value })}>
          <option value="">No date range</option>
          {fieldOptions(rangeFields, form.range).map((o) => (
            <option key={o.value} value={o.value}>
              {o.label}
            </option>
          ))}
        </select>
      </label>
      {form.range !== "" && (
        <>
          <label className="field">
            <span>Mode</span>
            <select value={form.mode} onChange={(e) => onChange({ ...form, mode: e.target.value as RangeMode })}>
              <option value="fixed">Fixed dates</option>
              <option value="last">Last N</option>
              <option value="follow">Follow the dashboard</option>
            </select>
          </label>
          {form.mode === "fixed" && (
            <div className="row">
              <label className="field">
                <span>From</span>
                <input type="datetime-local" value={form.from} onChange={(e) => onChange({ ...form, from: e.target.value })} />
              </label>
              <label className="field">
                <span>To</span>
                <input type="datetime-local" value={form.to} onChange={(e) => onChange({ ...form, to: e.target.value })} />
              </label>
            </div>
          )}
          {form.mode === "last" && (
            <div className="row">
              <label className="field">
                <span>Last</span>
                <input
                  type="number"
                  min={1}
                  max={MAX_LAST}
                  value={form.lastN}
                  onChange={(e) => onChange({ ...form, lastN: e.target.value })}
                />
              </label>
              <label className="field">
                <span>Unit</span>
                <select
                  value={form.lastUnit}
                  onChange={(e) => onChange({ ...form, lastUnit: e.target.value as RangeUnit })}
                >
                  {RANGE_UNITS.map((u) => (
                    <option key={u.value} value={u.value}>
                      {u.label}
                    </option>
                  ))}
                </select>
              </label>
            </div>
          )}
          {form.mode === "follow" && (
            <p className="hint">
              On a dashboard this report uses the dashboard's date range. Here and when opened on its own it shows all
              time.
            </p>
          )}
        </>
      )}

      <label className="field">
        <span>Chart</span>
        <select value={chart} onChange={(e) => onChange({ ...form, chart: e.target.value as Form["chart"] })}>
          {chartOptions(timeGroup).map((o) => (
            <option key={o.value} value={o.value}>
              {o.label}
            </option>
          ))}
        </select>
      </label>

      <div className="toggle-row">
        <Toggle label="Update automatically" checked={auto} onChange={onAuto} />
        <span>Update automatically</span>
        <select
          aria-label="Update every"
          value={everyMs}
          disabled={!auto}
          onChange={(e) => onEvery(Number(e.target.value))}
        >
          {EVERY.map((o) => (
            <option key={o.ms} value={o.ms}>
              {o.label}
            </option>
          ))}
        </select>
      </div>
    </div>
  );
}
