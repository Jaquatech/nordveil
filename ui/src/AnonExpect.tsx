import { expectText, groupLabels, MAX_EXPECT, optionText } from "./hysModel";
import { useCatalogue } from "./useCatalogue";

// AnonExpect is the "Expected tag types" control of one chosen field: Any (default), or the HysHys labels the
// field should hold, grouped as in the catalogue. A value counts as anonymized only when every tag in it is of an
// expected type.
export function AnonExpect({
  field,
  value,
  onChange,
}: {
  field: string;
  value: string[];
  onChange: (next: string[]) => void;
}) {
  const { catalogue, error } = useCatalogue();
  const groups = groupLabels(catalogue?.labels ?? []);
  const full = value.length >= MAX_EXPECT;

  const toggle = (label: string, on: boolean) =>
    onChange(on ? [...value, label] : value.filter((l) => l !== label));

  return (
    <details className="expect">
      <summary>
        Accepted tags: <strong>{expectText(value)}</strong>
      </summary>
      <div className="stack">
        <div className="toggle-row" role="group" aria-label={`Accepted tags of ${field}`}>
          <button className={value.length === 0 ? "btn small" : "btn quiet small"} aria-pressed={value.length === 0} onClick={() => onChange([])}>
            Any
          </button>
          <span className="hint">
            Any: whatever tag replaced the value is fine. To require certain tags, choose up to {MAX_EXPECT} (
            {value.length} chosen). A value with some other tag then shows as partly anonymized. This does not change
            what is detected: a value without a tag is always not anonymized.
          </span>
        </div>
        {error && <p className="hint">The list of tag types could not be loaded: {error}</p>}
        {catalogue === null && !error && <p className="hint">Loading tag types…</p>}
        {groups.map((g) => (
          <fieldset key={g.group} className="field">
            <legend>{g.group}</legend>
            {g.labels.map((l) => {
              const on = value.includes(l.label);
              return (
                <label key={l.label} className="check">
                  <input type="checkbox" checked={on} disabled={!on && full} onChange={(e) => toggle(l.label, e.target.checked)} />
                  <span>{optionText(l)}</span>
                </label>
              );
            })}
          </fieldset>
        ))}
      </div>
    </details>
  );
}
