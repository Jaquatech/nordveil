import type { AnonResult, AnonStatus } from "./api";
import { formatPercent, pct, STATUSES, sumCounts } from "./anonModel";
import { StatusBar } from "./AnonSummary";

// AnonFields is the "Per field" table. When onPick is given, clicking a count lists the messages with that status.
export function AnonFields({
  fields,
  onPick,
}: {
  fields: AnonResult["fields"];
  onPick?: (field: string, status: AnonStatus) => void;
}) {
  return (
    <div className="scroll">
      <table>
        <thead>
          <tr>
            <th>Field</th>
            {STATUSES.map((s) => (
              <th key={s.key}>{s.label}</th>
            ))}
            <th>Share</th>
          </tr>
        </thead>
        <tbody>
          {fields.map((f) => {
            const total = sumCounts(f);
            return (
              <tr key={f.name}>
                <td className="mono">{f.name}</td>
                {STATUSES.map((s) => (
                  <td key={s.key}>
                    {onPick ? (
                      <button
                        className="linkbtn"
                        disabled={f[s.key] === 0}
                        onClick={() => onPick(f.name, s.key)}
                        aria-label={`List ${s.label} messages for ${f.name}`}
                      >
                        {f[s.key].toLocaleString()}
                      </button>
                    ) : (
                      f[s.key].toLocaleString()
                    )}{" "}
                    <span className="hint">{formatPercent(pct(f[s.key], total))}</span>
                  </td>
                ))}
                <td className="statcell">
                  <StatusBar counts={f} small />
                </td>
              </tr>
            );
          })}
        </tbody>
      </table>
    </div>
  );
}
