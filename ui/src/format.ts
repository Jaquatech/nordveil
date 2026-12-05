import type { FieldType } from "./api";

const samples: Record<FieldType, unknown> = {
  string: "text",
  number: 12.5,
  integer: 42,
  boolean: true,
  datetime: "2026-01-31T12:00:00Z",
};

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

// psQuote escapes text for a PowerShell single-quoted string.
export function psQuote(text: string): string {
  return text.replace(/'/g, "''");
}
