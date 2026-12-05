import type { ReportResult } from "./api";

// CSV export of a shown report result. Pure except downloadCsv, which saves the text as a file.
// Semicolon separated, CRLF line ends, UTF-8 with a byte order mark so Excel reads the characters right.

export interface CsvGroup {
  name: string; // the group-by field name, the first column's header
  numeric: boolean; // a number field: its keys are numbers, not text
}

export interface CsvOptions {
  group: CsvGroup | null;
  decimals: number | null; // the result's decimals: values are padded to them when not null
  decimalComma: boolean; // the user's locale writes 1,5 rather than 1.5
}

const BOM = "﻿";
const PLAIN_NUMBER = /^-?\d+(\.\d+)?$/;

// guardFormula stops a text cell being read as a formula: a leading ' keeps it as text.
function guardFormula(text: string): string {
  return /^[=+\-@\t\r]/.test(text) ? `'${text}` : text;
}

// quoteCell wraps a cell in double quotes when it holds a separator, a quote or a line break.
function quoteCell(text: string): string {
  return /[;"\r\n]/.test(text) ? `"${text.replace(/"/g, '""')}"` : text;
}

// numberText writes a plain number with the report's decimal mark. Text that is not a plain number is returned as is.
function numberText(text: string, decimalComma: boolean): string {
  return decimalComma && PLAIN_NUMBER.test(text) ? text.replace(".", ",") : text;
}

// valueCell writes an aggregate: "" for null, otherwise padded with zeros to the decimals, and never rounded.
function valueCell(value: string | null, decimals: number | null, decimalComma: boolean): string {
  if (value === null) return "";
  if (!PLAIN_NUMBER.test(value)) return guardFormula(value);
  if (decimals === null) return numberText(value, decimalComma);
  const dot = value.indexOf(".");
  const digits = dot < 0 ? 0 : value.length - dot - 1;
  if (digits >= decimals) return numberText(value, decimalComma);
  const padded = (dot < 0 ? value + "." : value) + "0".repeat(decimals - digits);
  return numberText(padded, decimalComma);
}

// groupCell writes a group key. A number key keeps its sign; any other key is guarded against formulas.
function groupCell(key: string, group: CsvGroup, decimalComma: boolean): string {
  if (key === "") return "";
  if (group.numeric && PLAIN_NUMBER.test(key)) return numberText(key, decimalComma);
  return guardFormula(key);
}

// buildCsv writes the shown result: one row per group, or one row with the total when there is no grouping.
// The sample records are never written.
export function buildCsv(result: ReportResult, options: CsvOptions): string {
  const { group, decimals, decimalComma } = options;
  const header = [group ? guardFormula(group.name) : "Total", "Value", "Records"];
  const rows: string[][] = group
    ? result.rows.map((r) => [
        groupCell(r.key, group, decimalComma),
        valueCell(r.value, decimals, decimalComma),
        String(r.count),
      ])
    : [["Total", valueCell(result.total.value, decimals, decimalComma), String(result.total.count)]];
  const lines = [header, ...rows].map((cells) => cells.map(quoteCell).join(";") + "\r\n");
  return BOM + lines.join("");
}

// csvFileName keeps letters, digits, spaces, - and _ from the report name, plus .csv. An empty name is "report".
export function csvFileName(reportName: string): string {
  const base = reportName.replace(/[^\p{L}\p{Nd} _-]/gu, "").trim();
  return `${base === "" ? "report" : base}.csv`;
}

// downloadCsv saves the text as a file through a temporary link, then releases the object URL.
export function downloadCsv(fileName: string, text: string): void {
  const url = URL.createObjectURL(new Blob([text], { type: "text/csv;charset=utf-8" }));
  const link = document.createElement("a");
  link.href = url;
  link.download = fileName;
  document.body.append(link);
  link.click();
  link.remove();
  setTimeout(() => URL.revokeObjectURL(url), 0);
}
