import type { AnonCounts } from "./api";
import { formatPercent, pct, RECORD_RULE, STATUSES, sumCounts } from "./anonModel";

// StatusBar is one horizontal 100% stacked bar of the four statuses. Segments are named for screen readers.
export function StatusBar({ counts, small }: { counts: AnonCounts; small?: boolean }) {
  const total = sumCounts(counts);
  const label = STATUSES.map((s) => `${s.label} ${counts[s.key]}`).join(", ");
  return (
    <div className={small ? "statbar small" : "statbar"} role="img" aria-label={label}>
      {total === 0 && <span className="statbar-empty" />}
      {STATUSES.map((s) =>
        counts[s.key] > 0 ? (
          <span key={s.key} style={{ width: `${pct(counts[s.key], total)}%`, background: s.color }} />
        ) : null,
      )}
    </div>
  );
}

// AnonSummary is the headline: the number of messages, the bar, and each status with count and percent.
export function AnonSummary({ total, counts }: { total: number; counts: AnonCounts }) {
  return (
    <div className="stack">
      <div className="headline">
        <span className="big">{total.toLocaleString()}</span>
        <span>{total === 1 ? "message" : "messages"}</span>
      </div>
      <StatusBar counts={counts} />
      <ul className="statlist">
        {STATUSES.map((s) => (
          <li key={s.key}>
            <i style={{ background: s.color }} aria-hidden="true" />
            <span>
              <b>{s.label}</b> {counts[s.key].toLocaleString()} · {formatPercent(pct(counts[s.key], total))}
            </span>
          </li>
        ))}
      </ul>
      <p className="hint">{RECORD_RULE}</p>
    </div>
  );
}
