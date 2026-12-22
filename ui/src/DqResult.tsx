import { useEffect, useMemo, useRef, useState } from "react";
import type { DqRecordStatus, DqResult as Result } from "./api";
import { DqChart, DqLegend } from "./DqChart";
import { DqFields, DqProblems } from "./DqFields";
import { DqMessages } from "./DqMessages";
import { DqSummary } from "./DqSummary";
import { fillBuckets, type FilledBucket, type MessageFilter } from "./dqModel";

// DqResult is the result area of a check: over time, headline, problems found, per field and the messages. The
// saved tells the message list that counts may be old. allowMessages enables raw stored record inspection (admin only).
// Give it a key that changes with the result, so its choices start again for a new result.
export function DqResult({
  result,
  saved,
  allowMessages = false,
}: {
  result: Result;
  saved: boolean;
  allowMessages?: boolean;
}) {
  const [mode, setMode] = useState<"count" | "percent">("count");
  const [chartField, setChartField] = useState<string | null>(null);
  const [showMessages, setShowMessages] = useState(false);
  const [filter, setFilter] = useState<MessageFilter>({ status: "invalid", field: null, bucket: null });
  const items = useMemo(() => fillBuckets(result.series, result.bucket), [result]);

  // A click on a count or a column brings the message list into view. jump counts those clicks.
  const messagesRef = useRef<HTMLElement>(null);
  const [jump, setJump] = useState(0);
  useEffect(() => {
    if (jump > 0) messagesRef.current?.scrollIntoView({ behavior: "smooth", block: "start" });
  }, [jump]);

  function pickField(field: string, status: DqRecordStatus) {
    setFilter({ status, field, bucket: null });
    setShowMessages(true);
    setJump((n) => n + 1);
  }

  function pickBucket(item: FilledBucket) {
    setFilter((f) => ({ ...f, bucket: f.bucket?.label === item.label ? null : item }));
    setShowMessages(true);
    setJump((n) => n + 1);
  }

  return (
    <div className="preview">
      <section className="panel">
        <div className="panel-head">
          <h2>Over time</h2>
          <div className="toggle-row">
            <div className="toggle-row" role="group" aria-label="Chart values">
              {(["count", "percent"] as const).map((m) => (
                <button
                  key={m}
                  className={mode === m ? "btn small" : "btn quiet small"}
                  aria-pressed={mode === m}
                  onClick={() => setMode(m)}
                >
                  {m === "count" ? "Count" : "Percent"}
                </button>
              ))}
            </div>
            <select
              aria-label="Fields in the chart"
              value={chartField ?? ""}
              onChange={(e) => setChartField(e.target.value === "" ? null : e.target.value)}
            >
              <option value="">All selected fields</option>
              {result.fields.map((f) => (
                <option key={f.name} value={f.name}>
                  {f.name}
                </option>
              ))}
            </select>
          </div>
        </div>
        {items.length === 0 ? (
          <p className="hint">No messages in this range.</p>
        ) : (
          <>
            <DqChart
              items={items}
              mode={mode}
              field={chartField}
              selected={allowMessages ? (filter.bucket?.label ?? null) : null}
              onSelect={allowMessages ? pickBucket : undefined}
            />
            <DqLegend />
            <p className="hint">
              Each column is one {result.bucket}.{allowMessages ? " Click a column to list its messages." : ""}
            </p>
          </>
        )}
      </section>

      <section className="panel">
        <DqSummary total={result.total} counts={result.records} />
      </section>

      <section className="panel">
        <h2>Problems found</h2>
        <DqProblems result={result} onPick={allowMessages ? pickField : undefined} />
      </section>

      <section className="panel">
        <h2>Per field</h2>
        <DqFields fields={result.fields} onPick={allowMessages ? pickField : undefined} />
      </section>

      {allowMessages && (
        <section className="panel" ref={messagesRef}>
          <div className="panel-head">
            <h2>Messages</h2>
            <button className="btn quiet small" aria-expanded={showMessages} onClick={() => setShowMessages(!showMessages)}>
              {showMessages ? "Hide messages" : "Show messages"}
            </button>
          </div>
          {showMessages ? (
            <DqMessages result={result} definition={result.definition} filter={filter} saved={saved} onFilter={setFilter} />
          ) : (
            <p className="hint">The list of messages loads when you open it.</p>
          )}
        </section>
      )}
    </div>
  );
}
