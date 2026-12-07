import type { Field } from "./api";
import { hasDate, hasMinMax, hasText, hasUnique, ruleSummary, type RuleForm } from "./dqModel";

// DqRules is the folded "Rules: ..." block of one ticked field: only the rules that fit its type.
export function DqRules({
  field,
  value,
  problem,
  onChange,
}: {
  field: Field;
  value: RuleForm;
  problem: string;
  onChange: (next: RuleForm) => void;
}) {
  const set = (patch: Partial<RuleForm>) => onChange({ ...value, ...patch });
  const text = (label: string, key: "min" | "max" | "minLength" | "maxLength", type: "number" | "text" = "number") => (
    <label className="field">
      <span>{label}</span>
      <input type={type} inputMode="decimal" value={value[key]} onChange={(e) => set({ [key]: e.target.value })} />
    </label>
  );
  const check = (label: string, key: "required" | "type" | "unique" | "notFuture") => (
    <label className="check">
      <input type="checkbox" checked={value[key]} onChange={(e) => set({ [key]: e.target.checked })} />
      <span>{label}</span>
    </label>
  );

  return (
    <details className="dq-rules">
      <summary>
        Rules: {ruleSummary(field.type, value)}
        {problem && <span className="badge fail">{problem}</span>}
      </summary>
      <div className="stack">
        {check("Required", "required")}
        {check("Type check", "type")}
        {hasMinMax(field.type) && (
          <div className="row">
            {text("Min", "min")}
            {text("Max", "max")}
          </div>
        )}
        {hasText(field.type) && (
          <>
            <div className="row">
              {text("Min length", "minLength")}
              {text("Max length", "maxLength")}
            </div>
            <label className="field">
              <span>Pattern</span>
              <input className="mono" value={value.pattern} onChange={(e) => set({ pattern: e.target.value })} />
              <span className="hint">
                A regular expression (RE2 syntax). The text passes when the pattern matches any part of it; use ^ and $ to
                require the whole text.
              </span>
            </label>
            <label className="field">
              <span>Allowed values</span>
              <textarea className="mono" rows={4} value={value.allowed} onChange={(e) => set({ allowed: e.target.value })} />
              <span className="hint">One value per line.</span>
            </label>
          </>
        )}
        {hasUnique(field.type) && check("Unique", "unique")}
        {hasDate(field.type) && (
          <>
            {check("Not in the future", "notFuture")}
            <label className="field">
              <span>Not before</span>
              <input type="datetime-local" value={value.notBefore} onChange={(e) => set({ notBefore: e.target.value })} />
            </label>
          </>
        )}
      </div>
    </details>
  );
}
