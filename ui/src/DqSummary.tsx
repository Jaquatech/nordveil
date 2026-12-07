import type { DqCounts, DqFieldCounts } from "./api";
import { formatPercent, pct } from "./anonModel";
import { RECORD_RULE, STATUSES, sumCounts, withSkipped } from "./dqModel";

// StatusBar is one horizontal 100% stacked bar of the statuses. Segments are named for screen readers.
export function StatusBar({ counts, small }: { counts: DqFieldCounts; small?: boolean }) {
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

// DqSummary is the headline: the number of messages, the bar, and each message status with count and percent.
export function DqSummary({ total, counts }: { total: number; counts: DqCounts }) {
  return (
    <div className="stack">
      <div className="headline">
        <span className="big">{total.toLocaleString()}</span>
        <span>{total === 1 ? "message" : "messages"}</span>
      </div>
      <StatusBar counts={withSkipped(counts)} />
      <ul className="statlist">
        {STATUSES.filter((s) => s.key !== "skipped").map((s) => (
          <li key={s.key}>
            <i style={{ background: s.color }} aria-hidden="true" />
            <span>
              <b>{s.label}</b> {counts[s.key as keyof DqCounts].toLocaleString()} ·{" "}
              {formatPercent(pct(counts[s.key as keyof DqCounts], total))}
            </span>
          </li>
        ))}
      </ul>
      <p className="hint">{RECORD_RULE}</p>
    </div>
  );
}
