import type { AnonFieldResult, HysCatalogue } from "./api";
import { labelMap, LEAK_NOTE } from "./hysModel";

// AnonLeaks is the "Possible leaks" section: per field, the kinds of personal data that the values which were not
// anonymized, or only partly, look like. The match is by pattern only; the message list says whether a check passed.
export function AnonLeaks({ fields, catalogue }: { fields: AnonFieldResult[]; catalogue: HysCatalogue | null }) {
  const known = labelMap(catalogue);
  const withLeaks = fields.filter((f) => (f.leaks ?? []).length > 0);
  return (
    <div className="stack">
      <p className="hint">{LEAK_NOTE}</p>
      {fields.every((f) => f.leaks === undefined) ? (
        <p className="hint">This result was saved before possible leaks were counted. Run the check again to see them.</p>
      ) : withLeaks.length === 0 ? (
        <p className="hint">No known kind of personal data was found in values that were not anonymized.</p>
      ) : (
        withLeaks.map((f) => (
          <div key={f.name} className="stack">
            <h3>
              <span className="mono">{f.name}</span>
            </h3>
            <div className="scroll">
              <table>
                <thead>
                  <tr>
                    <th>Type</th>
                    <th>Messages</th>
                  </tr>
                </thead>
                <tbody>
                  {(f.leaks ?? []).map((l) => (
                    <tr key={l.label}>
                      <td>
                        {known.get(l.label)?.summary ?? l.label} <span className="hint mono">{l.label}</span>
                      </td>
                      <td>{l.messages.toLocaleString()}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </div>
        ))
      )}
    </div>
  );
}
