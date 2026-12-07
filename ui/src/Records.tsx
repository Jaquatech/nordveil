import { useEffect, useRef, useState } from "react";
import { api, errorText, type Field, type StoredRecord } from "./api";
import { ErrorText } from "./common";
import { fieldDisplay, formatReceived } from "./format";

const PAGE_SIZE = 50;
const INTERVAL_MS = 3000;

// RecordsPanel shows the latest records of an API. It refreshes every few seconds while open and not paused.
// Requests never overlap: the next one is scheduled after the last one finishes.
export function RecordsPanel({ slug, fields }: { slug: string; fields: Field[] }) {
  const [records, setRecords] = useState<StoredRecord[] | null>(null);
  const [error, setError] = useState("");
  const [paused, setPaused] = useState(false);
  // The opened record is kept as a copy, so a refresh does not change or close the popup.
  const [open, setOpen] = useState<StoredRecord | null>(null);

  useEffect(() => {
    if (paused) return;
    const controller = new AbortController();
    let stopped = false;
    let timer = 0;
    const poll = async () => {
      try {
        const next = await api.records(slug, PAGE_SIZE, controller.signal);
        if (!stopped) {
          setRecords(next);
          setError("");
        }
      } catch (err) {
        if (!stopped) setError(errorText(err));
      } finally {
        if (!stopped) timer = window.setTimeout(poll, INTERVAL_MS);
      }
    };
    void poll();
    return () => {
      stopped = true;
      controller.abort();
      window.clearTimeout(timer);
    };
  }, [slug, paused]);

  const declared = fields.map((f) => f.name);
  const declaredSet = new Set(declared);

  return (
    <section className="panel records">
      <div className="panel-head">
        <h2>Incoming records</h2>
        <div className="actions">
          {!paused && <span className="badge live">Live</span>}
          <button className="btn quiet small" onClick={() => setPaused((p) => !p)}>
            {paused ? "Resume" : "Pause"}
          </button>
        </div>
      </div>
      <ErrorText message={error} />
      {records === null && <p className="hint">Loading…</p>}
      {records !== null && records.length === 0 && (
        <div className="empty">
          <p>No records yet</p>
        </div>
      )}
      {records !== null && records.length > 0 && (
        <div className="scroll">
          <table>
            <thead>
              <tr>
                <th>Received</th>
                {declared.map((n) => (
                  <th key={n}>{n}</th>
                ))}
                <th>Other</th>
              </tr>
            </thead>
            <tbody>
              {records.map((r) => {
                const tagged = new Set(r.taggedFields ?? []);
                const other = Object.keys(r.data).filter((k) => !declaredSet.has(k));
                const otherValues = Object.fromEntries(other.map((k) => [k, r.data[k]]));
                return (
                  <tr key={r.id} className="clickable" onClick={() => setOpen(r)}>
                    <td>
                      <button className="linkbtn" aria-haspopup="dialog">
                        {formatReceived(r.receivedAt)}
                      </button>
                    </td>
                    {fields.map((f) => {
                      const shown = fieldDisplay(f, r.data[f.name]);
                      return (
                        <td key={f.name} title={shown.title}>
                          {shown.text}
                          {tagged.has(f.name) && (
                            <>
                              {" "}
                              <span className="badge tag">anonymized</span>
                            </>
                          )}
                        </td>
                      );
                    })}
                    <td className="mono">
                      {other.length > 0 ? JSON.stringify(otherValues) : ""}
                      {other.some((k) => tagged.has(k)) && (
                        <>
                          {" "}
                          <span className="badge tag">anonymized</span>
                        </>
                      )}
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      )}
      {open && <RecordDialog record={open} fields={fields} onClose={() => setOpen(null)} />}
    </section>
  );
}

// RecordDialog shows every value of one record, one field per line. Esc, Close or a click outside closes it.
function RecordDialog({ record, fields, onClose }: { record: StoredRecord; fields: Field[]; onClose: () => void }) {
  const ref = useRef<HTMLDialogElement>(null);
  useEffect(() => {
    ref.current?.showModal();
  }, []);

  const tagged = new Set(record.taggedFields ?? []);
  const declared = new Set(fields.map((f) => f.name));
  const rows = [
    ...fields.map((f) => ({ name: f.name, text: fieldDisplay(f, record.data[f.name]).text })),
    ...Object.keys(record.data)
      .filter((k) => !declared.has(k))
      .map((k) => {
        const v = record.data[k];
        return { name: k, text: typeof v === "string" ? v : JSON.stringify(v) };
      }),
  ];

  return (
    <dialog
      ref={ref}
      className="record-dialog"
      aria-label="Record"
      onClose={onClose}
      onClick={(e) => {
        if (e.target === e.currentTarget) e.currentTarget.close();
      }}
    >
      <div className="record-body">
        <div className="panel-head">
          <h2>Record</h2>
          <button className="btn quiet small" onClick={() => ref.current?.close()}>
            Close
          </button>
        </div>
        <p className="hint">Received {formatReceived(record.receivedAt)}</p>
        <table>
          <tbody>
            {rows.map((row) => (
              <tr key={row.name}>
                <th scope="row" className="mono">
                  {row.name}
                </th>
                <td>
                  {row.text}
                  {tagged.has(row.name) && (
                    <>
                      {" "}
                      <span className="badge tag">anonymized</span>
                    </>
                  )}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
        <details>
          <summary>JSON as received</summary>
          <pre className="code">{JSON.stringify(record.data, null, 2)}</pre>
        </details>
      </div>
    </dialog>
  );
}
