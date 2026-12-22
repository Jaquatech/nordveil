import type { DqResult, DqRecordStatus } from "./api";
import { formatPercent, pct } from "./anonModel";
import { checkLabel, checkSentence, MISSING_SENTENCE, problemRows, STATUSES, sumCounts } from "./dqModel";
import { StatusBar } from "./DqSummary";

// DqProblems is "Problems found": each failed check per field with a plain sentence. When onPick is given, clicking
// a count lists the messages (a failed check is an invalid value; a missing one is required missing).
export function DqProblems({
  result,
  onPick,
}: {
  result: DqResult;
  onPick?: (field: string, status: DqRecordStatus) => void;
}) {
  const rows = problemRows(result);
  if (rows.length === 0) return <p className="hint">No problems found.</p>;
  return (
    <div className="scroll">
      <table>
        <thead>
          <tr>
            <th>Field</th>
            <th>Problem</th>
            <th>Values</th>
          </tr>
        </thead>
        <tbody>
          {rows.map((p) => (
            <tr key={`${p.field}/${p.check}`}>
              <td className="mono">{p.field}</td>
              <td>
                <b>{p.check === "missing" ? "Required missing" : checkLabel(p.check)}</b>:{" "}
                {p.check === "missing" ? MISSING_SENTENCE : checkSentence(p.check)}
              </td>
              <td>
                {onPick ? (
                  <button
                    className="linkbtn"
                    onClick={() => onPick(p.field, p.check === "missing" ? "missing" : "invalid")}
                    aria-label={`List messages: ${p.field}, ${p.check}`}
                  >
                    {p.count.toLocaleString()}
                  </button>
                ) : (
                  p.count.toLocaleString()
                )}{" "}
                <span className="hint">{formatPercent(pct(p.count, p.total))}</span>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

// DqFields is the "Per field" table. When onPick is given, clicking a count lists the messages with that status.
// Skipped values are not listed: they have no status of their own in a message.
export function DqFields({
  fields,
  onPick,
}: {
  fields: DqResult["fields"];
  onPick?: (field: string, status: DqRecordStatus) => void;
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
                    {s.key === "skipped" || !onPick ? (
                      f[s.key].toLocaleString()
                    ) : (
                      <button
                        className="linkbtn"
                        disabled={f[s.key] === 0}
                        onClick={() => onPick(f.name, s.key as DqRecordStatus)}
                        aria-label={`List ${s.label} messages for ${f.name}`}
                      >
                        {f[s.key].toLocaleString()}
                      </button>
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
