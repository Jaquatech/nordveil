import type { RangeUnit } from "./api";
import { choiceFromKey, choiceKey, clampLast, PRESETS, type RangeChoice } from "./dashboardModel";
import { MAX_LAST, RANGE_UNITS } from "./reportModel";

// RangePicker chooses the date range of a dashboard, and whether it applies to every report. Shared by the
// dashboard view (the viewer's choice for this visit) and the editor (the saved default).
export function RangePicker({
  choice,
  onChoice,
  override,
  onOverride,
}: {
  choice: RangeChoice;
  onChoice: (c: RangeChoice) => void;
  override?: boolean;
  onOverride?: (on: boolean) => void;
}) {
  return (
    <>
      <label className="field">
        <span>Date range</span>
        <select value={choiceKey(choice)} onChange={(e) => onChoice(choiceFromKey(e.target.value))}>
          <option value="all">All time</option>
          {PRESETS.map((p) => (
            <option key={p.key} value={p.key}>
              {p.label}
            </option>
          ))}
          <option value="custom">Last N...</option>
          <option value="between">Between dates</option>
        </select>
      </label>
      {choice.kind === "last" && <LastInputs n={choice.n} unit={choice.unit} onChange={onChoice} />}
      {choice.kind === "between" && <BetweenInputs from={choice.from} to={choice.to} onChange={onChoice} />}
      {onOverride !== undefined && (
        <label className="check">
          <input type="checkbox" checked={override ?? false} onChange={(e) => onOverride(e.target.checked)} />
          <span>Apply to all reports</span>
        </label>
      )}
    </>
  );
}

function LastInputs({
  n,
  unit,
  onChange,
}: {
  n: number;
  unit: RangeUnit;
  onChange: (c: RangeChoice) => void;
}) {
  return (
    <div className="row">
      <label className="field">
        <span>Last</span>
        <input
          type="number"
          min={1}
          max={MAX_LAST}
          value={n}
          onChange={(e) => onChange({ kind: "last", n: clampLast(Number(e.target.value)), unit })}
        />
      </label>
      <label className="field">
        <span>Unit</span>
        <select value={unit} onChange={(e) => onChange({ kind: "last", n, unit: e.target.value as RangeUnit })}>
          {RANGE_UNITS.map((u) => (
            <option key={u.value} value={u.value}>
              {u.label}
            </option>
          ))}
        </select>
      </label>
    </div>
  );
}

function BetweenInputs({
  from,
  to,
  onChange,
}: {
  from: string;
  to: string;
  onChange: (c: RangeChoice) => void;
}) {
  return (
    <div className="row">
      <label className="field">
        <span>From</span>
        <input type="datetime-local" value={from} onChange={(e) => onChange({ kind: "between", from: e.target.value, to })} />
      </label>
      <label className="field">
        <span>To</span>
        <input type="datetime-local" value={to} onChange={(e) => onChange({ kind: "between", from, to: e.target.value })} />
      </label>
    </div>
  );
}
