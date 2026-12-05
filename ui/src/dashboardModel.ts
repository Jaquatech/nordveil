import type { ReportDef } from "./api";
import { RECEIVED } from "./reportModel";

// Pure rules for dashboards: refresh intervals, the time window and the tile limit. No React here.

// MAX_TILES is the most tiles a dashboard holds. core refuses more.
export const MAX_TILES = 24;

export const REFRESH_OPTIONS: { value: number; label: string }[] = [
  { value: 0, label: "Off" },
  { value: 5, label: "5 s" },
  { value: 30, label: "30 s" },
  { value: 60, label: "1 min" },
  { value: 300, label: "5 min" },
];

export type WindowKey = "all" | "today" | "7d" | "30d";

export const WINDOWS: { value: WindowKey; label: string }[] = [
  { value: "all", label: "All time" },
  { value: "today", label: "Today" },
  { value: "7d", label: "Last 7 days" },
  { value: "30d", label: "Last 30 days" },
];

const DAY_MS = 24 * 60 * 60 * 1000;

// windowFrom is the start of a time window as an RFC 3339 instant, or null for all time. Today starts at local midnight.
export function windowFrom(key: WindowKey, now: Date): string | null {
  if (key === "all") return null;
  if (key === "today") {
    const start = new Date(now);
    start.setHours(0, 0, 0, 0);
    return start.toISOString();
  }
  const days = key === "7d" ? 7 : 30;
  return new Date(now.getTime() - days * DAY_MS).toISOString();
}

// withWindow replaces a report's own time range with the dashboard's window. All time keeps the report's range.
// The change is only in the definition that is run, never saved.
export function withWindow(def: ReportDef, from: string | null): ReportDef {
  if (from === null) return def;
  return { ...def, range: { field: RECEIVED, from, to: null } };
}
