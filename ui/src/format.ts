import type { Field, FieldType, MeasureOp } from "./api";

const samples: Record<FieldType, unknown> = {
  string: "text",
  number: 12.5,
  integer: 42,
  boolean: true,
  datetime: "2026-01-31T12:00:00Z",
  decimal: 12.5,
};

// fieldType is the type as the field table shows it, such as "decimal (2)".
export function fieldType(f: Field): string {
  return f.type === "decimal" ? `decimal (${f.decimals ?? 2})` : f.type;
}

// exampleRecord returns one record with a sample value for each named field.
export function exampleRecord(fields: { name: string; type: FieldType }[]): Record<string, unknown> {
  const record: Record<string, unknown> = {};
  for (const f of fields) {
    const name = f.name.trim();
    if (name !== "") record[name] = samples[f.type];
  }
  return record;
}

// slugify derives a slug from a name: lower case, a-z 0-9 and -, starting with a letter, at most 63 characters.
export function slugify(name: string): string {
  const slug = name
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^[^a-z]+/, "")
    .slice(0, 63);
  return slug.replace(/-+$/, "");
}

// sanitizeSlug keeps only the characters a slug may contain while the user types.
export function sanitizeSlug(value: string): string {
  return value.toLowerCase().replace(/[^a-z0-9-]/g, "");
}

const clock = { hour: "2-digit", minute: "2-digit", second: "2-digit", hourCycle: "h23" } as const;

// formatClock shows the time of day as HH:MM:SS in local time.
export function formatClock(date: Date): string {
  return date.toLocaleTimeString([], clock);
}

// formatReceived shows a stored time in local time. ClickHouse sends UTC as "2026-12-05 10:00:00.000".
export function formatReceived(receivedAt: string): string {
  const iso = receivedAt.includes("T") ? receivedAt : `${receivedAt.replace(" ", "T")}Z`;
  const date = new Date(iso);
  return Number.isNaN(date.getTime()) ? receivedAt : date.toLocaleString();
}

// displayValue turns a stored value into text. Strings are shown as they are.
export function displayValue(value: unknown): string {
  if (value === undefined) return "";
  if (typeof value === "string") return value;
  return JSON.stringify(value);
}

// addOne adds one unit in the last place to a string of decimal digits.
function addOne(digits: string): string {
  const out = digits.split("");
  for (let i = out.length - 1; i >= 0; i--) {
    if (out[i] !== "9") {
      out[i] = String(Number(out[i]) + 1);
      return out.join("");
    }
    out[i] = "0";
  }
  return "1" + out.join("");
}

// roundDecimal shows a number with exactly decimals digits after the point, rounding half away from zero.
// It works on the digits of String(value), so 1.005 becomes 1.01. Exponent-form numbers are returned as they are.
export function roundDecimal(value: number, decimals: number): string {
  const text = String(value);
  const m = /^(-?)(\d+)(?:\.(\d+))?$/.exec(text);
  if (!m) return text;
  const [, sign, whole, frac = ""] = m;
  if (frac.length <= decimals) {
    return sign + whole + (decimals > 0 ? "." + frac.padEnd(decimals, "0") : "");
  }
  let digits = whole + frac.slice(0, decimals);
  if (frac[decimals] >= "5") digits = addOne(digits);
  const point = digits.length - decimals;
  const shown = digits.slice(0, point) + (decimals > 0 ? "." + digits.slice(point) : "");
  return /[1-9]/.test(digits) ? sign + shown : shown;
}

// fieldDisplay is the text for a value in a field, and the original text when the shown text differs in value.
export function fieldDisplay(field: Field, value: unknown): { text: string; title?: string } {
  if (field.type === "decimal" && typeof value === "number") {
    const text = roundDecimal(value, field.decimals ?? 2);
    return Number(text) === value ? { text } : { text, title: String(value) };
  }
  if (field.type === "datetime" && typeof value === "string") {
    const text = formatReceived(value);
    return text === value ? { text } : { text, title: value };
  }
  return { text: displayValue(value) };
}

// decimalMark is the decimal separator of the user's locale.
export function decimalMark(): string {
  return new Intl.NumberFormat().formatToParts(1.1).find((p) => p.type === "decimal")?.value ?? ".";
}

// groupDigits adds the locale's thousands separators to the whole part of a plain decimal text. It is exact
// for any length, because it works on the digits and not on a float.
function groupDigits(text: string): string {
  const m = /^(-?)(\d+)(?:\.(\d+))?$/.exec(text);
  if (!m) return text;
  const [, sign, whole, frac] = m;
  return sign + BigInt(whole).toLocaleString() + (frac === undefined ? "" : decimalMark() + frac);
}

// formatNumberText shows a number text with thousands separators. With decimals it keeps exactly that many places,
// rounded per value. Without, it keeps at most maxDigits places and drops trailing zeros.
export function formatNumberText(text: string, decimals: number | null, maxDigits: number): string {
  if (!Number.isFinite(Number(text))) return text;
  let shown = roundDecimal(Number(text), decimals ?? maxDigits);
  if (decimals === null && shown.includes(".")) shown = shown.replace(/0+$/, "").replace(/\.$/, "");
  return groupDigits(shown);
}

// formatValue shows an aggregate: null is "-". Counts have no places, averages at most 2, other numbers at most 6,
// and a decimal measure keeps its decimals.
export function formatValue(value: string | null, op: MeasureOp, decimals: number | null): string {
  if (value === null) return "-";
  const maxDigits = op === "count" ? 0 : op === "avg" ? 2 : 6;
  return formatNumberText(value, decimals, maxDigits);
}

// formatKey shows a group key. An empty key is "(empty)"; a number key is shown like a number.
export function formatKey(key: string, field: Field): string {
  if (key === "") return "(empty)";
  if (field.type === "decimal") return formatNumberText(key, field.decimals ?? 2, 6);
  if (field.type === "number" || field.type === "integer") return formatNumberText(key, null, 6);
  return key;
}

// psQuote escapes text for a PowerShell single-quoted string.
export function psQuote(text: string): string {
  return text.replace(/'/g, "''");
}
