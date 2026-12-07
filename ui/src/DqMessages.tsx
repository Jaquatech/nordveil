import { useEffect, useRef, useState } from "react";
import { api, errorText, type DqDef, type DqRecord, type DqResult, type DqStatus } from "./api";
import { ErrorText } from "./common";
import { bucketName } from "./anonModel";
import { checkSentence, filterCounts, MESSAGE_TABS, statusInfo, type MessageFilter } from "./dqModel";

const PAGE = 50;

function StatusPill({ status }: { status: DqStatus }) {
  const s = statusInfo(status);
  return (
    <span className="badge status" style={{ borderColor: s.color }}>
      <i style={{ background: s.color }} aria-hidden="true" />
      {s.label}
    </span>
  );
}

// FieldSummary names the fields of a message under each status, as one short line of text.
function FieldSummary({ record }: { record: DqRecord }) {
  return (
    <>
      {(["invalid", "missing", "skipped", "ok"] as const).map((key) => {
        const names = Object.entries(record.fields)
          .filter(([, f]) => f.status === key)
          .map(([name]) => name);
        if (names.length === 0) return null;
        const s = statusInfo(key);
        return (
          <span key={key} className="field-status">
            <i className="dot" style={{ background: s.color }} aria-hidden="true" />
            <b>{s.label}:</b> <span className="mono">{names.join(", ")}</span>
          </span>
        );
      })}
    </>
  );
}

function valueText(v: unknown): string {
  if (v === undefined || v === null) return "";
  return typeof v === "string" ? v : JSON.stringify(v);
}

// MessageDialog shows one stored message: each checked field with its status, value and the checks it failed.
function MessageDialog({ record, onClose }: { record: DqRecord; onClose: () => void }) {
  const ref = useRef<HTMLDialogElement>(null);
  useEffect(() => {
    ref.current?.showModal();
  }, []);
  const data = (record.data ?? {}) as Record<string, unknown>;

  return (
    <dialog
      ref={ref}
      className="record-dialog"
      aria-label="Message"
      onClose={onClose}
      onClick={(e) => {
        if (e.target === e.currentTarget) e.currentTarget.close();
      }}
    >
      <div className="record-body">
        <div className="panel-head">
          <h2>Message</h2>
          <button className="btn quiet small" onClick={() => ref.current?.close()}>
            Close
          </button>
        </div>
        <p className="hint">
          Received {new Date(record.receivedAt).toLocaleString()} <StatusPill status={record.status} />
        </p>
        <table>
          <thead>
            <tr>
              <th>Field</th>
              <th>Status</th>
              <th>Value</th>
              <th>Failed checks</th>
            </tr>
          </thead>
          <tbody>
            {Object.entries(record.fields).map(([name, f]) => (
              <tr key={name}>
                <th scope="row" className="mono">
                  {name}
                </th>
                <td>
                  <StatusPill status={f.status} />
                </td>
                <td>{valueText(data[name])}</td>
                <td>
                  {f.status === "missing" && "A required value is absent, null or empty."}
                  {(f.checks ?? []).length > 0 && (
                    <ul className="explain">
                      {f.checks.map((c) => (
                        <li key={c}>{checkSentence(c)}</li>
                      ))}
                    </ul>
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

// DqMessages lists the stored messages with one status, 50 per page. It loads only when it is shown and when the
// filter or the page changes. The messages are the stored ones, so they can hold personal data.
export function DqMessages({
  result,
  definition,
  filter,
  saved,
  onFilter,
}: {
  result: DqResult;
  definition: DqDef;
  filter: MessageFilter;
  saved: boolean;
  onFilter: (next: MessageFilter) => void;
}) {
  const [page, setPage] = useState(0);
  const [data, setData] = useState<{ total: number; records: DqRecord[] } | null>(null);
  const [error, setError] = useState("");
  const [open, setOpen] = useState<DqRecord | null>(null);
  const counts = filterCounts(result, filter.field, filter.bucket);

  useEffect(() => setPage(0), [filter.status, filter.field, filter.bucket]);

  useEffect(() => {
    const control = new AbortController();
    setData(null);
    setError("");
    setOpen(null);
    api
      .dqRecords(
        {
          definition,
          status: filter.status,
          field: filter.field ?? undefined,
          from: filter.bucket?.from,
          to: filter.bucket?.to,
          limit: PAGE,
          offset: page * PAGE,
        },
        control.signal,
      )
      .then(setData, (err: unknown) => {
        if (!control.signal.aborted) setError(errorText(err));
      });
    return () => control.abort();
  }, [definition, filter.status, filter.field, filter.bucket, page]);

  const total = data?.total ?? counts[filter.status];
  const last = Math.max(0, Math.ceil(total / PAGE) - 1);

  return (
    <div className="stack">
      <p className="warning" role="note">
        These are stored messages. Values that broke a rule can contain personal data.
      </p>
      <div className="toggle-row" role="tablist" aria-label="Message status">
        {MESSAGE_TABS.map((key) => (
          <button
            key={key}
            role="tab"
            aria-selected={filter.status === key}
            className={filter.status === key ? "btn small" : "btn quiet small"}
            onClick={() => onFilter({ ...filter, status: key })}
          >
            {statusInfo(key).label} ({counts[key].toLocaleString()})
          </button>
        ))}
      </div>
      {(filter.field !== null || filter.bucket !== null) && (
        <div className="toggle-row">
          {filter.field !== null && (
            <button className="chip" onClick={() => onFilter({ ...filter, field: null })}>
              Field {filter.field} ×
            </button>
          )}
          {filter.bucket !== null && (
            <button className="chip" onClick={() => onFilter({ ...filter, bucket: null })}>
              {bucketName(result.bucket, filter.bucket.label)} ×
            </button>
          )}
        </div>
      )}
      <ErrorText message={error} />
      {data === null && !error && <p className="hint">Loading…</p>}
      {data !== null && data.records.length === 0 && <p className="hint">No messages with this status.</p>}
      {data !== null && data.records.length > 0 && (
        <div className="scroll">
          <table className="messages">
            <thead>
              <tr>
                <th />
                <th>Received</th>
                <th>Status</th>
                <th>Fields</th>
              </tr>
            </thead>
            <tbody>
              {data.records.map((r) => (
                <tr key={r.id}>
                  <td>
                    <button className="btn quiet small" aria-haspopup="dialog" onClick={() => setOpen(r)}>
                      Open
                    </button>
                  </td>
                  <td>{new Date(r.receivedAt).toLocaleString()}</td>
                  <td>
                    <StatusPill status={r.status} />
                  </td>
                  <td className="summary">
                    <FieldSummary record={r} />
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {open && <MessageDialog record={open} onClose={() => setOpen(null)} />}
      {data !== null && total > PAGE && (
        <div className="actions">
          <button className="btn quiet small" disabled={page === 0} onClick={() => setPage(page - 1)}>
            Previous
          </button>
          <span className="hint">
            Page {page + 1} of {last + 1}
          </span>
          <button className="btn quiet small" disabled={page >= last} onClick={() => setPage(page + 1)}>
            Next
          </button>
        </div>
      )}
      {saved && (
        <p className="hint">
          This is a saved result. The messages are listed as they are stored now, so they may have changed since the
          counts were saved.
        </p>
      )}
    </div>
  );
}
