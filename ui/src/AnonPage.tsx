import { useEffect, useState } from "react";
import { api, errorText, type AnonRunSummary, type AnonTemplate } from "./api";
import { ErrorText, go, notifyNav } from "./common";
import { formatReceived } from "./format";
import { formatPercent, pct, setHandoff } from "./anonModel";

// AnonPage lists the templates (checks to run again) and the saved results, and compares two saved results.
export function AnonPage() {
  const [templates, setTemplates] = useState<AnonTemplate[] | null>(null);
  const [runs, setRuns] = useState<AnonRunSummary[] | null>(null);
  const [error, setError] = useState("");
  const [confirming, setConfirming] = useState<string | null>(null); // "t1" or "r1"
  const [picked, setPicked] = useState<number[]>([]);

  useEffect(() => {
    let current = true;
    Promise.all([api.listAnonTemplates(), api.listAnonRuns()]).then(
      ([t, r]) => {
        if (!current) return;
        setTemplates(t);
        setRuns(r);
      },
      (err: unknown) => {
        if (current) setError(errorText(err));
      },
    );
    return () => {
      current = false;
    };
  }, []);

  async function remove(kind: "t" | "r", id: number) {
    setError("");
    try {
      if (kind === "t") {
        await api.deleteAnonTemplate(id);
        setTemplates((list) => (list ?? []).filter((t) => t.id !== id));
      } else {
        await api.deleteAnonRun(id);
        notifyNav();
        setRuns((list) => (list ?? []).filter((r) => r.id !== id));
        setPicked((p) => p.filter((x) => x !== id));
      }
    } catch (err) {
      setError(errorText(err));
    }
    setConfirming(null);
  }

  // At most two results are picked; a third pick replaces the oldest.
  const pick = (id: number, on: boolean) =>
    setPicked((p) => (on ? [...p.filter((x) => x !== id), id].slice(-2) : p.filter((x) => x !== id)));

  function Confirm({ kind, id }: { kind: "t" | "r"; id: number }) {
    if (confirming !== `${kind}${id}`) {
      return (
        <button className="linkbtn" onClick={() => setConfirming(`${kind}${id}`)}>
          Delete
        </button>
      );
    }
    return (
      <span className="actions">
        <span>Delete?</span>
        <button className="btn small" onClick={() => void remove(kind, id)}>
          Yes, delete
        </button>
        <button className="btn quiet small" onClick={() => setConfirming(null)}>
          Cancel
        </button>
      </span>
    );
  }

  return (
    <>
      <header className="page-head">
        <div>
          <h1>Anonymization</h1>
          <p className="sub">Check how many messages have their personal fields replaced by placeholder tags.</p>
        </div>
        <div className="actions">
          <a className="btn quiet small" href="#/anon/rules">HysHys rules</a>
          <button className="btn" onClick={() => go("#/anon/new")}>
            New check
          </button>
        </div>
      </header>
      <ErrorText message={error} />
      {(templates === null || runs === null) && !error && <p className="hint">Loading…</p>}

      {templates !== null && (
        <section className="panel">
          <h2>Templates</h2>
          {templates.length === 0 ? (
            <div className="empty">
              <p className="hint">A template keeps a check, so you can run it again on a new date range or another API.</p>
            </div>
          ) : (
            <div className="scroll">
              <table>
                <thead>
                  <tr>
                    <th>Name</th>
                    <th>API</th>
                    <th>Fields</th>
                    <th />
                  </tr>
                </thead>
                <tbody>
                  {templates.map((t) => (
                    <tr key={t.id}>
                      <td>
                        <a href={`#/anon/templates/${t.id}`}>{t.name}</a>
                      </td>
                      <td>{t.api}</td>
                      <td className="mono wrap-cell">{t.definition.fields.join(", ")}</td>
                      <td>
                        <span className="actions">
                          <button
                            className="btn small"
                            onClick={() => {
                              setHandoff({ run: true });
                              go(`#/anon/templates/${t.id}`);
                            }}
                          >
                            Run
                          </button>
                          <a className="btn quiet small" href={`#/anon/templates/${t.id}`}>Edit</a>
                          <Confirm kind="t" id={t.id} />
                        </span>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </section>
      )}

      {runs !== null && (
        <section className="panel">
          <div className="panel-head">
            <h2>Saved results</h2>
            <button
              className="btn quiet small"
              disabled={picked.length !== 2}
              onClick={() => go(`#/anon/compare?a=${picked[0]}&b=${picked[1]}`)}
            >
              Compare selected
            </button>
          </div>
          {runs.length === 0 ? (
            <div className="empty">
              <p className="hint">Saved results keep the counts of a check, so you can compare checks over time.</p>
            </div>
          ) : (
            <div className="scroll">
              <table>
                <thead>
                  <tr>
                    <th>
                      <span className="sr-only">Pick to compare</span>
                    </th>
                    <th>Name</th>
                    <th>API</th>
                    <th>Created</th>
                    <th>Anonymized</th>
                    <th>Not anonymized</th>
                    <th />
                  </tr>
                </thead>
                <tbody>
                  {runs.map((r) => (
                    <tr key={r.id}>
                      <td>
                        <input
                          type="checkbox"
                          aria-label={`Pick ${r.name} to compare`}
                          checked={picked.includes(r.id)}
                          onChange={(e) => pick(r.id, e.target.checked)}
                        />
                      </td>
                      <td>{r.name}</td>
                      <td>{r.api}</td>
                      <td>{formatReceived(r.createdAt)}</td>
                      <td>{formatPercent(pct(r.records.ok, r.total))}</td>
                      <td>{formatPercent(pct(r.records.failed, r.total))}</td>
                      <td>
                        <span className="actions">
                          <a className="btn quiet small" href={`#/anon/runs/${r.id}`}>Open</a>
                          <Confirm kind="r" id={r.id} />
                        </span>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </section>
      )}
    </>
  );
}
