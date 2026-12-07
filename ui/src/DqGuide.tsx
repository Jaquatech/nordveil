import { useState } from "react";
import { CHECKS, STATUSES } from "./dqModel";

const KEY = "nordveil.dqGuide";

// DqGuide explains how to run a check and read its result. It stays closed once the user closes it.
export function DqGuide() {
  const [open, setOpen] = useState(() => {
    try {
      return window.localStorage.getItem(KEY) !== "closed";
    } catch {
      return true;
    }
  });

  function remember(next: boolean) {
    setOpen(next);
    try {
      window.localStorage.setItem(KEY, next ? "open" : "closed");
    } catch {
      // Storage may be blocked; the guide then opens again next time.
    }
  }

  return (
    <details className="panel guide" open={open} onToggle={(e) => remember(e.currentTarget.open)}>
      <summary>How to use this check and read the results</summary>
      <div className="stack">
        <h3>Run a check</h3>
        <ol>
          <li>Choose a released API. Rules are suggested for it, and the fields that got rules are ticked.</li>
          <li>Tick or untick fields and open Rules to change them. Only the rules that fit the field's type are shown.</li>
          <li>Suggest again starts over with the suggested rules. The suggestions come from the stored data, so check them.</li>
          <li>Choose the date range and how to group time, then select Run check.</li>
          <li>Save as template keeps the settings. Save results keeps the counts, so two results can be compared.</li>
        </ol>
        <h3>What the statuses mean</h3>
        <ul>
          {STATUSES.map((s) => (
            <li key={s.key}>
              <b>{s.label}</b>: {s.meaning}.
            </li>
          ))}
        </ul>
        <h3>What the checks mean</h3>
        <ul>
          {Object.values(CHECKS).map((c) => (
            <li key={c.label}>
              <b>{c.label}</b>: {c.sentence}
            </li>
          ))}
        </ul>
        <h3>Read the result</h3>
        <ul>
          <li>The headline counts whole messages. One invalid field makes the message invalid.</li>
          <li>Over time shows when problems happened. Click a column to list its messages.</li>
          <li>Problems found names each failed check per field. Click a count to list those messages.</li>
          <li>Per field shows the counts of every status. A field with only placeholder tags is skipped, not checked.</li>
        </ul>
      </div>
    </details>
  );
}
