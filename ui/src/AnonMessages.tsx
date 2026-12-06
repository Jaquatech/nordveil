import { Fragment, useEffect, useState } from "react";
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
      lines.push({ field, text: `Unexpected tag type: expected ${expectText(expect?.[field])}, found ${unexpected.join(", ")}.` });
    }
  }
  return lines;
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
  const [open, setOpen] = useState<string | null>(null);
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
          <table>
            <thead>
              <tr>
                <th>Received</th>
                <th>Status</th>
                <th>Fields</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {data.records.map((r) => {
                const lines = explain(r, known, definition.expect);
                return (
                <Fragment key={r.id}>
                  <tr>
                    <td>{new Date(r.receivedAt).toLocaleString()}</td>
                    <td>
                      <StatusPill status={r.status} />
                    </td>
                    <td>
                      {Object.entries(r.fields).map(([name, f]) => (
                        <span key={name} className="field-status">
                          <span className="mono">{name}</span> <StatusPill status={f.status} />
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
                        </span>
                      ))}
                    </td>
                    <td>
                      <button
                        className="linkbtn"
                        aria-expanded={open === r.id}
                        onClick={() => setOpen(open === r.id ? null : r.id)}
                      >
                        {open === r.id ? "Hide" : "Show"}
                      </button>
                    </td>
                  </tr>
                  {lines.length > 0 && (
                    <tr>
                      <td colSpan={4}>
                        <ul className="explain">
                          {lines.map((line, i) => (
                            <li key={i}>
                              <span className="mono">{line.field}</span> {line.text}
                            </li>
                          ))}
                        </ul>
                      </td>
                    </tr>
                  )}
                  {open === r.id && (
                    <tr>
                      <td colSpan={4}>
                        <pre className="code">{JSON.stringify(r.data, null, 2)}</pre>
                      </td>
                    </tr>
                  )}
                </Fragment>
                );
              })}
            </tbody>
          </table>
        </div>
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
