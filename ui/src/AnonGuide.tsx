import { useState } from "react";
import { STATUSES } from "./anonModel";

const KEY = "nordveil.anonGuide";

// AnonGuide explains how to run a check and read its result. It stays closed once the user closes it.
export function AnonGuide() {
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
          <li>Choose a released API. Its not reportable fields are selected for you.</li>
          <li>Tick the fields that should hold only placeholder tags, such as names, emails and phone numbers.</li>
          <li>Optional: under Accepted tags, require certain tags for a field. Another tag then counts as partly anonymized. A value without a tag is never accepted.</li>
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
        <h3>Read the result</h3>
        <ul>
          <li>The headline counts whole messages. One field without a tag makes the message not anonymized.</li>
          <li>Over time shows when problems happened. Click a column to list its messages.</li>
          <li>Per field shows which field fails. Click a count to list those messages.</li>
          <li>Tags and rules shows which tag types arrived.</li>
          <li>
            Possible leaks looks for known patterns in values that were not anonymized, such as email, phone, IP address,
            IBAN, card and Finnish ID. It does not detect names, organisations, IMEI, IMSI or other countries' IDs, so an
            empty list is not proof that nothing leaked.
          </li>
          <li>Free text with a tag and other text shows as partly anonymized. Read those messages to check the rest.</li>
        </ul>
      </div>
    </details>
  );
}
