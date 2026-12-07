import { useEffect, useRef, useState } from "react";
import { api, errorText, type AnonDef, type AnonRecord, type AnonResult, type HysLabel } from "./api";
import { ErrorText } from "./common";
import { bucketName, filterCounts, MESSAGE_TABS, statusInfo, type MessageFilter } from "./anonModel";
import { explainDetected, expectText, labelMap, NOT_IN_CATALOGUE, unexpectedLabels } from "./hysModel";
import { useCatalogue } from "./useCatalogue";

const PAGE = 50;

function StatusPill({ status }: { status: AnonRecord["status"] }) {
  const s = statusInfo(status);
  return (
    <span className="badge status" style={{ borderColor: s.color }}>
      <i style={{ background: s.color }} aria-hidden="true" />
      {s.label}
    </span>
  );
}

// explain says in words why the fields of a message fail: the rule of each leak that was detected, and the tag
// types that were not expected. Only labels and catalogue text, never a value.
function explain(r: AnonRecord, known: Map<string, HysLabel>, expect: AnonDef["expect"]): { field: string; text: string }[] {
  const lines: { field: string; text: string }[] = [];
  for (const [field, f] of Object.entries(r.fields)) {
    for (const d of f.detected) {
      const entry = known.get(d.label);
      if (entry) lines.push({ field, text: explainDetected(entry, d.checked) });
    }
    const unexpected = unexpectedLabels(f.labels, expect?.[field]);
    if (unexpected.length > 0) {
      lines.push({ field, text: `Tag not accepted: accepted are ${expectText(expect?.[field])}, found ${unexpected.join(", ")}.` });
    }
  }
  return lines;
}

// FieldSummary names the fields of a message under each status, as one short line of text.
function FieldSummary({ record }: { record: AnonRecord }) {
  return (
    <>
      {MESSAGE_TABS.map((key) => {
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

// MessageDialog shows one stored message: each checked field with its status, value, tags and possible leaks.
function MessageDialog({
  record,
  known,
  lines,
  onClose,
}: {
  record: AnonRecord;
  known: Map<string, HysLabel>;
  lines: { field: string; text: string }[];
  onClose: () => void;
}) {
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
                <td>
                  {valueText(data[name])}
                  {f.labels.map((label) => (
                    <span key={label} className="badge tag-chip" title={known.get(label)?.summary ?? NOT_IN_CATALOGUE}>
                      {label}
                    </span>
                  ))}
                  {f.detected.map((d) => (
                    <span key={d.label} className="badge tag" title={known.get(d.label)?.summary}>
                      Leak: {d.label}, {d.checked ? "checked" : "pattern only"}
                    </span>
                  ))}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
        {lines.length > 0 && (
          <ul className="explain">
            {lines.map((line, i) => (
              <li key={i}>
                <span className="mono">{line.field}</span> {line.text}
              </li>
            ))}
          </ul>
        )}
        <details>
          <summary>JSON as received</summary>
          <pre className="code">{JSON.stringify(record.data, null, 2)}</pre>
        </details>
      </div>
    </dialog>
  );
}

// AnonMessages lists the stored messages with one status, 50 per page. It loads only when it is shown and when
// the filter or the page changes. The messages are the stored ones, so they can hold personal data.
export function AnonMessages({
  result,
  definition,
  filter,
  saved,
  onFilter,
}: {
  result: AnonResult;
  definition: AnonDef;
  filter: MessageFilter;
  saved: boolean;
  onFilter: (next: MessageFilter) => void;
}) {
  const [page, setPage] = useState(0);
  const [data, setData] = useState<{ total: number; records: AnonRecord[] } | null>(null);
  const [error, setError] = useState("");
  const [open, setOpen] = useState<AnonRecord | null>(null);
  const counts = filterCounts(result, filter.field, filter.bucket);
  const known = labelMap(useCatalogue().catalogue);

  useEffect(() => setPage(0), [filter.status, filter.field, filter.bucket]);

  useEffect(() => {
    const control = new AbortController();
    setError("");
    setOpen(null);
    api
      .anonRecords(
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
        These are stored messages. Values that failed anonymization can contain personal data.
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
      {open && (
        <MessageDialog
          record={open}
          known={known}
          lines={explain(open, known, definition.expect)}
          onClose={() => setOpen(null)}
        />
      )}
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
