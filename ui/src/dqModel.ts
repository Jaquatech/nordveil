import type { Api, DqBucketRow, DqCounts, DqDef, DqFieldCounts, DqResult, DqRule, DqStatus, Field, FieldType } from "./api";
import { browserZone, buildRange, describeRange, nextLabel, rangeFields, type RangeFields } from "./anonModel";
import { toLocalInput, toRFC3339 } from "./reportModel";

// The data quality check: statuses, check names, chart math, and the form that becomes a definition.
// Pure: no React here.

export const MAX_RULES = 30; // fields with rules; the server refuses more
export const MAX_UNIQUE = 3; // fields with the unique rule; the server refuses more
export const MAX_ALLOWED = 50;
export const MAX_ALLOWED_LENGTH = 100;
export const MAX_PATTERN = 200;
export const MAX_TEXT_LENGTH = 1_000_000;

export interface StatusInfo {
  key: DqStatus;
  label: string;
  meaning: string;
  color: string;
}

// STATUSES is the order of the statuses in a column, bottom to top, and in the legend.
export const STATUSES: StatusInfo[] = [
  { key: "ok", label: "Valid", meaning: "every rule of the field passed", color: "#2fa37a" },
  { key: "invalid", label: "Invalid", meaning: "a value broke at least one rule", color: "#c9364d" },
  { key: "missing", label: "Required missing", meaning: "a required field is absent, null or empty", color: "#9aa7bd" },
  { key: "skipped", label: "Skipped (anonymized)", meaning: "the value is only placeholder tags, so no rule is applied", color: "#6b86a8" },
];

// MESSAGE_TABS is the order of the status tabs of the message list. A message is never skipped.
export const MESSAGE_TABS: Exclude<DqStatus, "skipped">[] = ["invalid", "missing", "ok"];

export const RECORD_RULE =
  "A message counts as Invalid when any chosen field breaks a rule; Required missing when no field is invalid but a " +
  "required one is missing; otherwise Valid. A skipped field counts as neither.";

export function statusInfo(key: DqStatus): StatusInfo {
  return STATUSES.find((s) => s.key === key)!;
}

// CHECKS says each check in words: its name in the result, a short label and what a failure means.
export const CHECKS: Record<string, { label: string; sentence: string }> = {
  type: { label: "Type", sentence: "The value is not of the declared type." },
  min: { label: "Minimum", sentence: "The number is below the minimum." },
  max: { label: "Maximum", sentence: "The number is above the maximum." },
  minLength: { label: "Minimum length", sentence: "The text is shorter than the minimum length." },
  maxLength: { label: "Maximum length", sentence: "The text is longer than the maximum length." },
  pattern: { label: "Pattern", sentence: "The text does not contain a match for the pattern." },
  allowed: { label: "Allowed values", sentence: "The value is not one of the allowed values." },
  duplicate: { label: "Unique", sentence: "The value occurs in more than one message in this range." },
  future: { label: "Not in the future", sentence: "The date is later than when the message was received." },
  tooOld: { label: "Not before", sentence: "The date is before the earliest allowed date." },
};

export function checkLabel(name: string): string {
  return CHECKS[name]?.label ?? name;
}

export function checkSentence(name: string): string {
  return CHECKS[name]?.sentence ?? `The value failed the ${name} check.`;
}

export const MISSING_SENTENCE = "A required value is absent, null or empty.";

// Counts

export function sumCounts(c: DqFieldCounts): number {
  return c.ok + c.invalid + c.missing + c.skipped;
}

// withSkipped gives the counts of a record the shape of a field's counts.
export function withSkipped(c: DqCounts): DqFieldCounts {
  return { ...c, skipped: 0 };
}

const NO_COUNTS: DqFieldCounts = { ok: 0, invalid: 0, missing: 0, skipped: 0 };

// countsOf is the counts of a column: the records, or one field.
export function countsOf(b: DqBucketRow, field: string | null): DqFieldCounts {
  if (field === null) return withSkipped(b.records);
  return b.fields[field] ?? NO_COUNTS;
}

export type FilledBucket = DqBucketRow & { empty: boolean };

const MAX_COLUMNS = 1000;

// fillBuckets adds an empty column for every bucket without records between the first and the last (as the
// anonymization chart does). Too many columns: the series as it is.
export function fillBuckets(series: DqBucketRow[], bucket: DqResult["bucket"]): FilledBucket[] {
  const real: FilledBucket[] = series.map((b) => ({ ...b, empty: false }));
  if (real.length < 2) return real;
  const out: FilledBucket[] = [];
  const last = real[real.length - 1].label;
  let label = real[0].label;
  for (let n = 0; n <= MAX_COLUMNS; n++) {
    const found = real.filter((b) => b.label === label);
    out.push(...(found.length > 0 ? found : [{ from: "", to: "", label, total: 0, records: { ok: 0, invalid: 0, missing: 0 }, fields: {}, empty: true }]));
    if (label === last) return out;
    const next = nextLabel(label, bucket);
    if (next === label || next > last) return out;
    label = next;
  }
  return real;
}

export function maxTotal(items: FilledBucket[], field: string | null): number {
  return items.reduce((m, b) => Math.max(m, sumCounts(countsOf(b, field))), 0);
}

export interface Segment {
  status: DqStatus;
  value: number;
  y0: number;
  y1: number;
  round: boolean;
}

// stackSegments lays out one column bottom to top in STATUSES order (see the anonymization chart).
export function stackSegments(counts: DqFieldCounts, mode: "count" | "percent", y: (v: number) => number, gap = 2): Segment[] {
  const total = sumCounts(counts);
  const out: Segment[] = [];
  let base = 0;
  for (const s of STATUSES) {
    const n = counts[s.key];
    if (n === 0) continue;
    const value = mode === "percent" ? (n / total) * 100 : n;
    const y1 = y(base + value);
    let y0 = y(base) - (out.length > 0 ? gap : 0);
    if (y0 - y1 < 1) y0 = y1 + 1;
    out.push({ status: s.key, value, y0, y1, round: false });
    base += value;
  }
  if (out.length > 0) out[out.length - 1].round = true;
  return out;
}

// Message list filter

export interface MessageFilter {
  status: Exclude<DqStatus, "skipped">;
  field: string | null;
  bucket: DqBucketRow | null; // a clicked column
}

// filterCounts are the counts the status tabs show for the current field and column.
export function filterCounts(result: DqResult, field: string | null, bucket: DqBucketRow | null): DqFieldCounts {
  if (bucket) return countsOf(bucket, field);
  if (field === null) return withSkipped(result.records);
  return result.fields.find((f) => f.name === field) ?? NO_COUNTS;
}

// problemRows lists what went wrong per field: each failed check, then the missing values. Only counts above 0.
export interface Problem {
  field: string;
  check: string; // a check name, or "missing"
  count: number;
  total: number;
}

export function problemRows(result: DqResult): Problem[] {
  const out: Problem[] = [];
  for (const f of result.fields) {
    const total = sumCounts(f);
    for (const name of Object.keys(CHECKS)) {
      const count = f.checks?.[name] ?? 0;
      if (count > 0) out.push({ field: f.name, check: name, count, total });
    }
    if (f.missing > 0) out.push({ field: f.name, check: "missing", count: f.missing, total });
  }
  return out;
}

// The rules form

export interface RuleForm {
  required: boolean;
  type: boolean;
  min: string;
  max: string;
  minLength: string;
  maxLength: string;
  pattern: string;
  allowed: string; // one value per line
  unique: boolean;
  notFuture: boolean;
  notBefore: string; // datetime-local
}

export const emptyRule: RuleForm = {
  required: false,
  type: false,
  min: "",
  max: "",
  minLength: "",
  maxLength: "",
  pattern: "",
  allowed: "",
  unique: false,
  notFuture: false,
  notBefore: "",
};

// RULE_TYPES says which field types take which rules; required and type go with every type.
const NUMERIC: FieldType[] = ["number", "integer", "decimal"];
export const hasMinMax = (t: FieldType) => NUMERIC.includes(t);
export const hasText = (t: FieldType) => t === "string";
export const hasUnique = (t: FieldType) => t === "string" || t === "integer";
export const hasDate = (t: FieldType) => t === "datetime";

// startRule is the rule a newly ticked field starts with: required as the schema says, and the type check.
export function startRule(field: Field): RuleForm {
  return { ...emptyRule, required: field.required, type: true };
}

export interface DqForm extends RangeFields {
  api: string;
  fields: string[]; // ticked
  rules: Record<string, RuleForm>;
}

export function allowedLines(text: string): string[] {
  return [...new Set(text.split("\n").filter((l) => l.trim() !== ""))];
}

const wholeNumber = (text: string) => text.trim() !== "" && Number.isInteger(Number(text));

// ruleOf turns the form of one field into a rule, or says what is wrong. Rules of other types are ignored.
export function ruleOf(type: FieldType, f: RuleForm): { rule: DqRule; problem: "" } | { rule: null; problem: string } {
  const rule: DqRule = {};
  if (f.required) rule.required = true;
  if (f.type) rule.type = true;
  if (hasMinMax(type)) {
    for (const k of ["min", "max"] as const) {
      if (f[k].trim() === "") continue;
      if (!Number.isFinite(Number(f[k]))) return { rule: null, problem: `${checkLabel(k)} is not a number.` };
      rule[k] = Number(f[k]);
    }
    if (rule.min !== undefined && rule.max !== undefined && rule.min > rule.max) {
      return { rule: null, problem: "Minimum is above the maximum." };
    }
  }
  if (hasText(type)) {
    for (const k of ["minLength", "maxLength"] as const) {
      if (f[k].trim() === "") continue;
      const n = Number(f[k]);
      if (!wholeNumber(f[k]) || n < 0 || n > MAX_TEXT_LENGTH) {
        return { rule: null, problem: `${checkLabel(k)} must be a whole number from 0 to ${MAX_TEXT_LENGTH.toLocaleString()}.` };
      }
      rule[k] = n;
    }
    if (rule.minLength !== undefined && rule.maxLength !== undefined && rule.minLength > rule.maxLength) {
      return { rule: null, problem: "Minimum length is above the maximum length." };
    }
    if (f.pattern !== "") {
      if (f.pattern.length > MAX_PATTERN) return { rule: null, problem: `The pattern is over ${MAX_PATTERN} characters.` };
      rule.pattern = f.pattern;
    }
    const allowed = allowedLines(f.allowed);
    if (allowed.length > MAX_ALLOWED) return { rule: null, problem: `At most ${MAX_ALLOWED} allowed values.` };
    if (allowed.some((v) => v.length > MAX_ALLOWED_LENGTH)) {
      return { rule: null, problem: `An allowed value is over ${MAX_ALLOWED_LENGTH} characters.` };
    }
    if (allowed.length > 0) rule.allowed = allowed;
  }
  if (hasUnique(type) && f.unique) rule.unique = true;
  if (hasDate(type)) {
    if (f.notFuture) rule.notFuture = true;
    if (f.notBefore !== "") {
      const iso = toRFC3339(f.notBefore);
      if (iso === null) return { rule: null, problem: "Not before is not a date." };
      rule.notBefore = iso;
    }
  }
  // The server does not count Required alone as a rule.
  const others = Object.keys(rule).filter((k) => k !== "required");
  if (others.length === 0) return { rule: null, problem: "Choose at least one rule besides Required." };
  return { rule, problem: "" };
}

// ruleSummary names the rules of a field for the folded block: "Required, Type check, Min 0".
export function ruleSummary(type: FieldType, f: RuleForm): string {
  const { rule } = ruleOf(type, f);
  const parts: string[] = [];
  if (!rule) {
    // An incomplete form: still say what is set.
    if (f.required) parts.push("Required");
    if (f.type) parts.push("Type check");
    return parts.length > 0 ? parts.join(", ") : "none yet";
  }
  const r = rule;
  if (r.required) parts.push("Required");
  if (r.type) parts.push("Type check");
  if (r.min !== undefined) parts.push(`Min ${r.min}`);
  if (r.max !== undefined) parts.push(`Max ${r.max}`);
  if (r.minLength !== undefined) parts.push(`Min length ${r.minLength}`);
  if (r.maxLength !== undefined) parts.push(`Max length ${r.maxLength}`);
  if (r.pattern !== undefined) parts.push("Pattern");
  if (r.allowed) parts.push(`${r.allowed.length} allowed`);
  if (r.unique) parts.push("Unique");
  if (r.notFuture) parts.push("Not in the future");
  if (r.notBefore) parts.push("Not before");
  return parts.join(", ");
}

// ruleToForm fills the form of a field from a saved or suggested rule.
export function ruleToForm(rule: DqRule): RuleForm {
  return {
    required: rule.required === true,
    type: rule.type === true,
    min: rule.min === undefined ? "" : String(rule.min),
    max: rule.max === undefined ? "" : String(rule.max),
    minLength: rule.minLength === undefined ? "" : String(rule.minLength),
    maxLength: rule.maxLength === undefined ? "" : String(rule.maxLength),
    pattern: rule.pattern ?? "",
    allowed: (rule.allowed ?? []).join("\n"),
    unique: rule.unique === true,
    notFuture: rule.notFuture === true,
    notBefore: rule.notBefore ? toLocalInput(rule.notBefore) : "",
  };
}

export function releasedApis(apis: Api[]): Api[] {
  return apis.filter((a) => a.releasedFields !== null);
}

// declaredFields are the fields a check may choose: the released schema, in its order.
export function declaredFields(api: Api | undefined): Field[] {
  return api?.releasedFields ?? [];
}

export function newDqForm(apiSlug: string): DqForm {
  return { api: apiSlug, fields: [], rules: {}, mode: "all", lastN: "7", unit: "day", from: "", to: "", bucket: "auto" };
}

// applyRules ticks the fields that have a rule (in the order of the schema, at most MAX_RULES) and fills them in.
export function applyRules(form: DqForm, api: Api | undefined, rules: Record<string, DqRule>): DqForm {
  const fields = declaredFields(api).filter((f) => rules[f.name] !== undefined).slice(0, MAX_RULES);
  const filled: Record<string, RuleForm> = {};
  for (const f of fields) filled[f.name] = ruleToForm(rules[f.name]);
  return { ...form, fields: fields.map((f) => f.name), rules: filled };
}

// problemOf says what is wrong with the rules of the ticked fields, field by field; "" when all is well.
export function problemOf(form: DqForm, api: Api | undefined): Record<string, string> {
  const out: Record<string, string> = {};
  const byName = new Map(declaredFields(api).map((f) => [f.name, f]));
  let unique = 0;
  for (const name of form.fields) {
    const field = byName.get(name);
    if (!field) {
      out[name] = "This field is not in the API.";
      continue;
    }
    const { rule, problem } = ruleOf(field.type, form.rules[name] ?? emptyRule);
    if (problem) {
      out[name] = problem;
    } else if (rule?.unique && ++unique > MAX_UNIQUE) {
      out[name] = `At most ${MAX_UNIQUE} fields can be unique.`;
    }
  }
  return out;
}

// buildDqDef turns the form into a definition, or null while the form is not complete.
export function buildDqDef(form: DqForm, api: Api | undefined): DqDef | null {
  if (form.api === "" || form.fields.length < 1 || form.fields.length > MAX_RULES) return null;
  const range = buildRange(form);
  if (range === undefined) return null;
  const types = new Map(declaredFields(api).map((f) => [f.name, f.type]));
  const rules: Record<string, DqRule> = {};
  for (const name of form.fields) {
    const type = types.get(name);
    if (type === undefined) return null;
    const { rule } = ruleOf(type, form.rules[name] ?? emptyRule);
    if (rule === null) return null;
    rules[name] = rule;
  }
  if (Object.values(rules).filter((r) => r.unique).length > MAX_UNIQUE) return null;
  return { api: form.api, rules, range, bucket: form.bucket, tz: browserZone() };
}

// formFromDqDef fills the form from a saved or resolved definition. Fields come in the order of the schema when
// it is known.
export function formFromDqDef(def: DqDef, api?: Api): DqForm {
  const names = Object.keys(def.rules);
  const order = declaredFields(api).map((f) => f.name);
  const fields = [...order.filter((n) => names.includes(n)), ...names.filter((n) => !order.includes(n))];
  const rules: Record<string, RuleForm> = {};
  for (const n of fields) rules[n] = ruleToForm(def.rules[n]);
  return { api: def.api, fields, rules, ...rangeFields(def.range), bucket: def.bucket };
}

// describeDef says a definition in words.
export function describeDef(def: DqDef): string {
  const names = Object.keys(def.rules);
  return `${names.length} ${names.length === 1 ? "field" : "fields"} (${names.join(", ")}) of ${def.api}, ${describeRange(def.range)}`;
}

// Handing a definition to the editor across a route change. Kept in memory only, and taken once.
interface Handoff {
  def?: DqDef;
  run?: boolean;
}

let handoff: Handoff | null = null;

export function setHandoff(h: Handoff): void {
  handoff = h;
}

export function takeHandoff(): Handoff | null {
  const h = handoff;
  handoff = null;
  return h;
}
