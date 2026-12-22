import { useEffect, useState } from "react";
import { api, errorText, type DqRunSummary, type DqTemplate } from "./api";
import { ErrorText, go, notifyNav } from "./common";
import { formatReceived } from "./format";
import { formatPercent, pct } from "./anonModel";
import { setHandoff } from "./dqModel";

// DqPage lists the templates (checks to run again) and the saved results, and compares two saved results.
export function DqPage() {
  const [templates, setTemplates] = useState<DqTemplate[] | null>(null);
  const [runs, setRuns] = useState<DqRunSummary[] | null>(null);
  const [error, setError] = useState("");
  const [confirming, setConfirming] = useState<string | null>(null); // "t1" or "r1"
  const [picked, setPicked] = useState<number[]>([]);

  useEffect(() => {
    let current = true;
    Promise.all([api.listDqTemplates(), api.listDqRuns()]).then(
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
        await api.deleteDqTemplate(id);
        setTemplates((list) => (list ?? []).filter((t) => t.id !== id));
      } else {
        await api.deleteDqRun(id);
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
          <h1>Data quality</h1>
          <p className="sub">Check that the values of your messages follow rules: required, type, range, pattern and more.</p>
        </div>
        <div className="actions">
          <button className="btn" onClick={() => go("#/dq/new")}>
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
                        <a href={`#/dq/templates/${t.id}`}>{t.name}</a>
                      </td>
                      <td>{t.api}</td>
                      <td className="mono wrap-cell">{Object.keys(t.definition.rules).join(", ")}</td>
                      <td>
                        <span className="actions">
                          <button
                            className="btn small"
                            onClick={() => {
                              setHandoff({ run: true });
                              go(`#/dq/templates/${t.id}`);
                            }}
                          >
                            Run
                          </button>
                          <a className="btn quiet small" href={`#/dq/templates/${t.id}`}>Edit</a>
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
              onClick={() => go(`#/dq/compare?a=${picked[0]}&b=${picked[1]}`)}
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
                    <th>Valid</th>
                    <th>Invalid</th>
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
                      <td>{formatPercent(pct(r.records.invalid, r.total))}</td>
                      <td>
                        <span className="actions">
                          <a className="btn quiet small" href={`#/dq/runs/${r.id}`}>Open</a>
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
