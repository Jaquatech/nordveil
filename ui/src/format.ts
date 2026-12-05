import type { Field, FieldType } from "./api";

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
  return { text: displayValue(value) };
}

// psQuote escapes text for a PowerShell single-quoted string.
export function psQuote(text: string): string {
  return text.replace(/'/g, "''");
}
