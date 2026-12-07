import type { Api } from "./api";
import { declaredFields, MAX_FIELDS, releasedApis, type AnonForm } from "./anonModel";
import { AnonExpect } from "./AnonExpect";
import { withExpect } from "./hysModel";
import { RangeControls } from "./RangeControls";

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

      <RangeControls form={form} onChange={onChange} />
    </div>
  );
}
