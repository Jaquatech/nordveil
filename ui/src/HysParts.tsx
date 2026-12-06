import type { HysLabel, HysRule } from "./api";
import { countryText, ruleDefaultText } from "./hysModel";

// LabelInfo is the short explanation of a tag type: what it is, where it is used, the countries and the check of
// each rule. It is the body of "What is this?".
export function LabelInfo({ label }: { label: HysLabel }) {
  return (
    <div className="stack what">
      <p>{label.summary}</p>
      <p>
        <strong>Used for:</strong> {label.usedFor}
      </p>
      <p>
        <strong>Countries:</strong> {countryText(label)}
      </p>
      <div>
        <strong>Rules</strong>
        <ul className="rule-list">
          {label.rules.map((r, i) => (
            <li key={i}>
              <span className="mono">{r.name}</span>: {r.check}
            </li>
          ))}
        </ul>
      </div>
    </div>
  );
}

// RuleCard is one rule in full: stage, default, confidence, check, pattern and keywords.
export function RuleCard({ rule }: { rule: HysRule }) {
  return (
    <div className="rule-card">
      <h4>{rule.name}</h4>
      <p className="rule-facts">
        <span className="badge">{rule.stage === "Post" ? "Post rule" : "Pre rule"}</span>{" "}
        <span className={rule.defaultOn ? "badge live" : "badge draft"}>{ruleDefaultText(rule)}</span>{" "}
        <span className="badge">Country: {rule.country}</span>{" "}
        {rule.confidence !== "" && <span className="badge tag">Confidence: {rule.confidence}</span>}
      </p>
      <p>
        <strong>Check:</strong> {rule.check}
      </p>
      <div>
        <strong>Pattern</strong>
        <pre className="code">{rule.pattern}</pre>
      </div>
      {rule.keywords.length > 0 && (
        <p>
          <strong>Keywords:</strong> {rule.keywords.join(", ")}
        </p>
      )}
    </div>
  );
}
