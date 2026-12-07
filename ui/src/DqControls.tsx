import type { Api } from "./api";
import { declaredFields, emptyRule, MAX_RULES, problemOf, releasedApis, startRule, type DqForm } from "./dqModel";
import { DqRules } from "./DqRules";
import { RangeControls } from "./RangeControls";

// DqControls are the controls of a check: API, fields (each ticked one with its rules), date range and grouping.
export function DqControls({
  form,
  apis,
  onChange,
  onApi,
}: {
  form: DqForm;
  apis: Api[];
  onChange: (next: DqForm) => void;
  onApi: (slug: string) => void;
}) {
  const released = releasedApis(apis);
  const current = apis.find((a) => a.slug === form.api);
  const fields = declaredFields(current);
  const known = new Set(fields.map((f) => f.name));
  const missing = form.fields.filter((name) => !known.has(name)); // ticked, but not in this API
  const problems = problemOf(form, current);
  const full = form.fields.length >= MAX_RULES;

  const toggle = (name: string, on: boolean) => {
    const field = fields.find((f) => f.name === name);
    onChange({
      ...form,
      fields: on ? [...form.fields, name] : form.fields.filter((n) => n !== name),
      rules: on ? { ...form.rules, [name]: form.rules[name] ?? (field ? startRule(field) : emptyRule) } : form.rules,
    });
  };

  return (
    <div className="stack">
      <div className="field">
        <span>API</span>
        {released.length === 0 ? (
          <p className="hint">
            No released APIs yet. <a href="#/apis">Release an API</a> to check it.
          </p>
        ) : (
          <select value={form.api} onChange={(e) => onApi(e.target.value)}>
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
          Fields <span className="hint">({form.fields.length} of at most {MAX_RULES} chosen)</span>
        </legend>
        {fields.length === 0 && missing.length === 0 && <p className="hint">This API has no fields.</p>}
        {fields.map((f) => {
          const on = form.fields.includes(f.name);
          return (
            <div key={f.name}>
              <label className="check">
                <input type="checkbox" checked={on} disabled={!on && full} onChange={(e) => toggle(f.name, e.target.checked)} />
                <span className="mono">{f.name}</span>
                <span className="badge tag">{f.type}</span>
              </label>
              {on && (
                <DqRules
                  field={f}
                  value={form.rules[f.name] ?? emptyRule}
                  problem={problems[f.name] ?? ""}
                  onChange={(next) => onChange({ ...form, rules: { ...form.rules, [f.name]: next } })}
                />
              )}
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
