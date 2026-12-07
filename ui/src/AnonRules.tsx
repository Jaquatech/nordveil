import { useState } from "react";
import { ErrorText } from "./common";
import { countryText, filterLabels, groupLabels } from "./hysModel";
import { RuleCard } from "./HysParts";
import { useCatalogue } from "./useCatalogue";

// AnonRules is the page "HysHys rules" (#/anon/rules): every tag type, grouped, searchable. Opening one shows what
// it is, where it is used, the countries and each rule with its check and pattern.
export function AnonRules() {
  const { catalogue, error } = useCatalogue();
  const [query, setQuery] = useState("");
  const shown = filterLabels(catalogue?.labels ?? [], query);
  const groups = groupLabels(shown);

  return (
    <>
      <header className="page-head">
        <div>
          <h1>HysHys rules</h1>
          <p className="sub">
            What each tag in an anonymized message means, and the rules that make it. <a className="btn quiet small" href="#/anon">Back to anonymization</a>
          </p>
        </div>
      </header>
      <ErrorText message={error} />
      {catalogue === null && !error && <p className="hint">Loading…</p>}
      {catalogue !== null && (
        <section className="panel stack">
          <label className="field">
            <span>Search</span>
            <input
              type="search"
              placeholder="Tag type, description, rule name or country"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
            />
          </label>
          <p className="hint" aria-live="polite">
            {shown.length} of {catalogue.labels.length} tag types
          </p>
          {groups.length === 0 && <p className="hint">No tag type matches the search.</p>}
          {groups.map((g) => (
            <div key={g.group} className="stack">
              <h2>{g.group}</h2>
              {g.labels.map((l) => (
                <details key={l.label} className="label-item">
                  <summary>
                    <span className="mono">{l.label}</span> - {l.summary}{" "}
                    <span className={l.defaultOn ? "badge live" : "badge draft"}>{l.defaultOn ? "On by default" : "Off by default"}</span>
                  </summary>
                  <div className="stack">
                    <p>
                      <strong>Used for:</strong> {l.usedFor}
                    </p>
                    <p>
                      <strong>Countries:</strong> {countryText(l)}
                    </p>
                    <p className="hint">
                      {l.rules.length} {l.rules.length === 1 ? "rule" : "rules"}
                    </p>
                    {l.rules.map((r, i) => (
                      <RuleCard key={i} rule={r} />
                    ))}
                  </div>
                </details>
              ))}
            </div>
          ))}
        </section>
      )}
      {catalogue !== null && <p className="hint">Source: {catalogue.source}.</p>}
    </>
  );
}
