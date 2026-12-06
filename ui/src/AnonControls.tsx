import type { Api, AnonBucketName, RangeUnit } from "./api";
import { BUCKET_CHOICES, declaredFields, MAX_FIELDS, releasedApis, type AnonForm, type RangeMode } from "./anonModel";
import { AnonExpect } from "./AnonExpect";
import { withExpect } from "./hysModel";
import { MAX_LAST, RANGE_UNITS } from "./reportModel";

const MODES: { value: RangeMode; label: string }[] = [
  { value: "all", label: "All time" },
  { value: "last", label: "Last N" },
  { value: "between", label: "Between dates" },
];

function ExpectControl({ form, name, onChange }: { form: AnonForm; name: string; onChange: (next: AnonForm) => void }) {
  return (
    <AnonExpect
      field={name}
      value={form.expect[name] ?? []}
      onChange={(labels) => onChange({ ...form, expect: withExpect(form.expect, name, labels) })}
    />
  );
}

// AnonControls are the controls of a check: API, fields (each with its expected tag types), date range and the
// time grouping.
export function AnonControls({
  form,
  apis,
  onChange,
}: {
  form: AnonForm;
  apis: Api[];
  onChange: (next: AnonForm) => void;
}) {
  const released = releasedApis(apis);
  const current = apis.find((a) => a.slug === form.api);
  const fields = declaredFields(current);
  const known = new Set(fields.map((f) => f.name));
  const missing = form.fields.filter((name) => !known.has(name)); // chosen, but not in this API
  const full = form.fields.length >= MAX_FIELDS;

  const toggle = (name: string, on: boolean) =>
    onChange({
      ...form,
      fields: on ? [...form.fields, name] : form.fields.filter((n) => n !== name),
      expect: on ? form.expect : withExpect(form.expect, name, []),
    });

  return (
    <div className="stack">
      <div className="field">
        <span>API</span>
        {released.length === 0 ? (
          <p className="hint">
            No released APIs yet. <a href="#/apis">Release an API</a> to check it.
          </p>
        ) : (
          <select value={form.api} onChange={(e) => onChange({ ...form, api: e.target.value })}>
            {!released.some((a) => a.slug === form.api) && form.api !== "" && (
              <option value={form.api}>{form.api} (not released)</option>
            )}
            {released.map((a) => (
              <option key={a.slug} value={a.slug}>
                {a.name}
              </option>
            ))}
          </select>
        )}
      </div>

      <fieldset className="field">
        <legend>
          Fields <span className="hint">({form.fields.length} of at most {MAX_FIELDS} chosen)</span>
        </legend>
        {fields.length === 0 && missing.length === 0 && <p className="hint">This API has no fields.</p>}
        {fields.map((f) => {
          const on = form.fields.includes(f.name);
          return (
            <div key={f.name}>
              <label className="check">
                <input type="checkbox" checked={on} disabled={!on && full} onChange={(e) => toggle(f.name, e.target.checked)} />
                <span className="mono">{f.name}</span>
                {!f.reportable && <span className="badge tag">not reportable</span>}
              </label>
              {on && <ExpectControl form={form} name={f.name} onChange={onChange} />}
            </div>
          );
        })}
        {missing.map((name) => (
          <div key={name}>
            <label className="check">
              <input type="checkbox" checked onChange={() => toggle(name, false)} />
              <span className="mono">{name}</span>
              <span className="badge fail">not in this API</span>
            </label>
          </div>
        ))}
      </fieldset>

      <div className="field">
        <span>Date range</span>
        <div className="toggle-row" role="group" aria-label="Date range">
          {MODES.map((m) => (
            <button
              key={m.value}
              className={form.mode === m.value ? "btn small" : "btn quiet small"}
              aria-pressed={form.mode === m.value}
              onClick={() => onChange({ ...form, mode: m.value })}
            >
              {m.label}
            </button>
          ))}
        </div>
        {form.mode === "last" && (
          <div className="row">
            <label className="field">
              <span>Number</span>
              <input
                type="number"
                min={1}
                max={MAX_LAST}
                step={1}
                value={form.lastN}
                onChange={(e) => onChange({ ...form, lastN: e.target.value })}
              />
            </label>
            <label className="field">
              <span>Unit</span>
              <select value={form.unit} onChange={(e) => onChange({ ...form, unit: e.target.value as RangeUnit })}>
                {RANGE_UNITS.map((u) => (
                  <option key={u.value} value={u.value}>
                    {u.label}
                  </option>
                ))}
              </select>
            </label>
          </div>
        )}
        {form.mode === "between" && (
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
      </div>

      <label className="field">
        <span>Group time by</span>
        <select value={form.bucket} onChange={(e) => onChange({ ...form, bucket: e.target.value as AnonBucketName })}>
          {BUCKET_CHOICES.map((b) => (
            <option key={b.value} value={b.value}>
              {b.label}
            </option>
          ))}
        </select>
      </label>
    </div>
  );
}
