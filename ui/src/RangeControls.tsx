import type { AnonBucketName, RangeUnit } from "./api";
import { BUCKET_CHOICES, type RangeFields, type RangeMode } from "./anonModel";
import { MAX_LAST, RANGE_UNITS } from "./reportModel";

const MODES: { value: RangeMode; label: string }[] = [
  { value: "all", label: "All time" },
  { value: "last", label: "Last N" },
  { value: "between", label: "Between dates" },
];

// RangeControls are the date range and the time grouping of a check. The anonymization and the data quality
// checks share them.
export function RangeControls<T extends RangeFields>({ form, onChange }: { form: T; onChange: (next: T) => void }) {
  return (
    <>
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
    </>
  );
}
