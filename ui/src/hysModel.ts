import type { HysCatalogue, HysLabel, HysRule } from "./api";

// The HysHys rule catalogue as the anonymization screens use it: grouping, search, and the words that explain a
// tag or a leak. Pure: no React here.

export const MAX_EXPECT = 10; // the server refuses more expected tag types per field

export const NOT_IN_CATALOGUE = "Not in the HysHys catalogue (check the client)";
export const LEAK_NOTE = "Pattern match only. Open the messages to see whether a check also passed.";

export function labelMap(catalogue: HysCatalogue | null): Map<string, HysLabel> {
  return new Map((catalogue?.labels ?? []).map((l) => [l.label, l]));
}

// groupLabels keeps the order of the labels and the groups as the server sorts them.
export function groupLabels(labels: HysLabel[]): { group: string; labels: HysLabel[] }[] {
  const out: { group: string; labels: HysLabel[] }[] = [];
  for (const l of labels) {
    const last = out[out.length - 1];
    if (last && last.group === l.group) last.labels.push(l);
    else out.push({ group: l.group, labels: [l] });
  }
  return out;
}

// optionText is how a label shows in a choice: "EMAIL - Email address."
export function optionText(l: HysLabel): string {
  return `${l.label} - ${l.summary}`;
}

// filterLabels keeps the labels whose name, summary, countries or rule names hold the query, ignoring case.
export function filterLabels(labels: HysLabel[], query: string): HysLabel[] {
  const q = query.trim().toLowerCase();
  if (q === "") return labels;
  return labels.filter((l) =>
    [l.label, l.label.replace(/_/g, " "), l.summary, l.group, ...(l.countries ?? []), ...l.rules.map((r) => r.name)].some((text) =>
      text.toLowerCase().includes(q),
    ),
  );
}

function uniqueRuleNames(l: HysLabel): string[] {
  return [...new Set(l.rules.map((r) => r.name))];
}

// ruleNames shows the first two rule names of a label, then "+n" for the others: "IBAN" or "VAT (DE), VAT (ES) +40".
export function ruleNames(l: HysLabel | undefined): string {
  if (!l) return "";
  const names = uniqueRuleNames(l);
  const shown = names.slice(0, 2).join(", ");
  return names.length > 2 ? `${shown} +${names.length - 2}` : shown;
}

// mainRule is the rule a leak of this label is explained by: the first one that is on by default (the built-in).
export function mainRule(l: HysLabel): HysRule {
  return l.rules.find((r) => r.defaultOn) ?? l.rules[0];
}

// explainDetected says in words what a detected leak is: the rule, what it is and where it is used.
export function explainDetected(l: HysLabel, checked: boolean): string {
  const rule = mainRule(l);
  const how = checked ? "a check also passed" : "pattern only";
  return `${rule.name} (${how}): ${l.summary} Used for: ${l.usedFor}`;
}

// expectText says the expected tag types of a field: "Any", or the labels.
export function expectText(expect: string[] | undefined): string {
  return expect && expect.length > 0 ? expect.join(", ") : "Any";
}

// unexpectedLabels are the labels of a value that are not in the expected list. An empty list expects any.
export function unexpectedLabels(labels: string[], expect: string[] | undefined): string[] {
  if (!expect || expect.length === 0) return [];
  return labels.filter((l) => !expect.includes(l));
}

// withExpect returns the expected lists with the list of one field set; an empty list removes the field (any).
export function withExpect(
  expect: Record<string, string[]>,
  field: string,
  labels: string[],
): Record<string, string[]> {
  const next = { ...expect };
  if (labels.length === 0) delete next[field];
  else next[field] = labels;
  return next;
}

// countryText lists the countries of a label, or says it applies anywhere.
export function countryText(l: HysLabel): string {
  return l.countries && l.countries.length > 0 ? l.countries.join(", ") : "Any";
}

export function ruleDefaultText(r: HysRule): string {
  return r.defaultOn ? "On by default" : "Off by default";
}
