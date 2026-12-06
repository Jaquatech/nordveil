import type { AnonFieldResult, HysCatalogue } from "./api";
import { expectText, labelMap, NOT_IN_CATALOGUE, ruleNames } from "./hysModel";
import { LabelInfo } from "./HysParts";

// AnonTags is the "Tags and rules" section: per field, the tag types found in its anonymized and partly anonymized
// values, the HysHys rules behind each, and a plain explanation. A tag type outside the catalogue is flagged.
export function AnonTags({
  fields,
  expect,
  catalogue,
}: {
  fields: AnonFieldResult[];
  expect: Record<string, string[]> | undefined;
  catalogue: HysCatalogue | null;
}) {
  const known = labelMap(catalogue);
  if (fields.every((f) => f.labels === undefined)) {
    return <p className="hint">This result was saved before tag types were counted. Run the check again to see them.</p>;
  }
  return (
    <div className="stack">
      {fields.map((f) => {
        const labels = f.labels ?? [];
        const wrong = f.wrongLabel ?? 0;
        return (
          <div key={f.name} className="stack">
            <h3>
              <span className="mono">{f.name}</span>
            </h3>
            <p className="hint">Expected tag types: {expectText(expect?.[f.name])}</p>
            {wrong > 0 && (
              <p className="warning" role="note">
                Unexpected tag type: {wrong.toLocaleString()} {wrong === 1 ? "message" : "messages"}
              </p>
            )}
            {labels.length === 0 ? (
              <p className="hint">No tags in the values of this field.</p>
            ) : (
              <div className="scroll">
                <table>
                  <thead>
                    <tr>
                      <th>Tag type</th>
                      <th>Rules</th>
                      <th>Messages</th>
                      <th>Explanation</th>
                    </tr>
                  </thead>
                  <tbody>
                    {labels.map((t) => {
                      const entry = known.get(t.label);
                      const unexpected = expect?.[f.name] !== undefined && !expect[f.name].includes(t.label);
                      return (
                        <tr key={t.label}>
                          <td>
                            <span className="mono">{t.label}</span>
                            {unexpected && <> <span className="badge tag">Unexpected</span></>}
                          </td>
                          <td>{t.known ? ruleNames(entry) : "-"}</td>
                          <td>{t.messages.toLocaleString()}</td>
                          <td>
                            {!t.known ? (
                              <span className="badge fail">{NOT_IN_CATALOGUE}</span>
                            ) : entry ? (
                              <details className="what-is">
                                <summary>What is this?</summary>
                                <LabelInfo label={entry} />
                              </details>
                            ) : (
                              <span className="hint">Loading…</span>
                            )}
                          </td>
                        </tr>
                      );
                    })}
                  </tbody>
                </table>
              </div>
            )}
          </div>
        );
      })}
      <p className="hint">Messages: the number of messages whose value in the field has the tag type.</p>
    </div>
  );
}
