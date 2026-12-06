import type { DashboardRange, LastRange, RangeUnit, ReportDef, RunBody } from "./api";
import { formatReceived } from "./format";
import { MAX_LAST, RECEIVED, toLocalInput, toRFC3339 } from "./reportModel";

// Pure rules for dashboards: refresh intervals, the date range and the tile limit. No React here.

// MAX_TILES is the most tiles a dashboard holds. core refuses more.
export const MAX_TILES = 24;

export const REFRESH_OPTIONS: { value: number; label: string }[] = [
  { value: 0, label: "Off" },
  { value: 5, label: "5 s" },
  { value: 30, label: "30 s" },
  { value: 60, label: "1 min" },
  { value: 300, label: "5 min" },
];

// PRESETS are the quick ranges. Each is a "last" range, so every refresh counts from the moment it runs.
export const PRESETS: { key: string; label: string; last: LastRange }[] = [
  { key: "1h", label: "Last hour", last: { n: 1, unit: "hour" } },
  { key: "24h", label: "Last 24 hours", last: { n: 24, unit: "hour" } },
  { key: "7d", label: "Last 7 days", last: { n: 7, unit: "day" } },
  { key: "30d", label: "Last 30 days", last: { n: 30, unit: "day" } },
  { key: "90d", label: "Last 90 days", last: { n: 90, unit: "day" } },
];

// RangeChoice is the date range of the picker. between holds datetime-local text, where "" is open.
export type RangeChoice =
  | { kind: "all" }
  | { kind: "preset"; key: string }
  | { kind: "last"; n: number; unit: RangeUnit }
  | { kind: "between"; from: string; to: string };

function presetLast(key: string): LastRange | null {
  return PRESETS.find((p) => p.key === key)?.last ?? null;
}

// choiceKey is the picker option that shows a choice. "custom" is Last N.
export function choiceKey(c: RangeChoice): string {
  switch (c.kind) {
    case "all":
      return "all";
    case "preset":
      return c.key;
    case "last":
      return "custom";
    case "between":
      return "between";
  }
}

// choiceFromKey is the choice a picker option makes. Last N starts at 7 days; between starts open.
export function choiceFromKey(key: string): RangeChoice {
  if (key === "all") return { kind: "all" };
  if (key === "between") return { kind: "between", from: "", to: "" };
  if (key === "custom") return { kind: "last", n: 7, unit: "day" };
  return presetLast(key) ? { kind: "preset", key } : { kind: "all" };
}

// choiceFromRange reads a saved range into the picker. A last range that is a preset shows as that preset.
export function choiceFromRange(r: DashboardRange | null): RangeChoice {
  if (r === null) return { kind: "all" };
  if (r.last) {
    const preset = PRESETS.find((p) => p.last.n === r.last?.n && p.last.unit === r.last?.unit);
    return preset ? { kind: "preset", key: preset.key } : { kind: "last", n: r.last.n, unit: r.last.unit };
  }
  return { kind: "between", from: toLocalInput(r.from ?? ""), to: toLocalInput(r.to ?? "") };
}

// choiceRange is the range a choice saves and sends. All time is null. Presets and Last N are relative, so
// the server counts from each run. Between sends RFC 3339 times; when both are open it is all time.
export function choiceRange(c: RangeChoice): DashboardRange | null {
  if (c.kind === "all") return null;
  if (c.kind === "preset") {
    const last = presetLast(c.key);
    return last ? { last } : null;
  }
  if (c.kind === "last") return { last: { n: c.n, unit: c.unit } };
  const from = toRFC3339(c.from);
  const to = toRFC3339(c.to);
  if (from === null && to === null) return null;
  return { from, to };
}

// clampLast keeps a typed count of units inside the range core accepts.
export function clampLast(n: number): number {
  if (!Number.isFinite(n)) return 1;
  return Math.min(MAX_LAST, Math.max(1, Math.round(n)));
}

// tileFromDashboard reports whether the dashboard's range decides the range of a tile: the report follows the
// dashboard, or the dashboard applies its range to every report.
export function tileFromDashboard(def: ReportDef, override: boolean): boolean {
  return def.range?.follow === true || override;
}

// tileBody is the run body of one tile. A tile the dashboard decides runs with the dashboard's range, on the
// report's own range field (the received time when it has none). All time sends null, which removes the
// report's range for this run. Any other tile sends nothing and keeps its saved range. The body is never saved.
export function tileBody(def: ReportDef, range: DashboardRange | null, override: boolean): RunBody {
  if (!tileFromDashboard(def, override)) return {};
  if (range === null) return { range: null };
  const field = def.range?.field ?? RECEIVED;
  if (range.last) return { range: { field, last: range.last } };
  return { range: { field, from: range.from ?? null, to: range.to ?? null } };
}

// rangeText names a dashboard range in words, for a tile: "all time", "last 7 days" or the two times.
export function rangeText(r: DashboardRange | null): string {
  if (r === null) return "all time";
  if (r.last) return `last ${r.last.n} ${r.last.unit}${r.last.n === 1 ? "" : "s"}`;
  const from = r.from ? formatReceived(r.from) : "the start";
  const to = r.to ? formatReceived(r.to) : "now";
  return `${from} to ${to}`;
}
