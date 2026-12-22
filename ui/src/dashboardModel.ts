import type { Bucket, DashboardRange, LastRange, RangeDef, RangeUnit, ReportDef, RunBody, TileAccent, TileWidth } from "./api";
import { formatReceived } from "./format";
import { MAX_LAST, RECEIVED, toLocalInput, toRFC3339 } from "./reportModel";

// Pure rules for dashboards: refresh intervals, widths, accents, the date range and the tile limit. No React here.

// MAX_TILES is the most tiles a dashboard holds. core refuses more.
export const MAX_TILES = 24;

export const TILE_WIDTHS: { value: TileWidth; label: string }[] = [
  { value: "quarter", label: "Quarter (1/4)" },
  { value: "third", label: "Third (1/3)" },
  { value: "half", label: "Half (1/2)" },
  { value: "two-thirds", label: "Two thirds (2/3)" },
  { value: "full", label: "Full width" },
];

export const TILE_ACCENTS: { value: TileAccent; label: string }[] = [
  { value: "blue", label: "Blue" },
  { value: "green", label: "Green" },
  { value: "violet", label: "Violet" },
  { value: "aurora", label: "Aurora" },
];

export function accentFor(accent: TileAccent | undefined, index: number): TileAccent {
  return accent ?? TILE_ACCENTS[index % TILE_ACCENTS.length].value;
}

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

// choiceFromReportRange reads a saved report's range into the picker. Follow or absent starts at all time.
export function choiceFromReportRange(r: RangeDef | null): RangeChoice {
  if (r === null || r.follow) return { kind: "all" };
  return choiceFromRange({ last: r.last ?? null, from: r.from ?? null, to: r.to ?? null });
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
// report's range for this run. Any other tile sends nothing and keeps its saved range. Optional bucketOverride
// switches the time bucket for this view only. The body is never saved.
export function tileBody(
  def: ReportDef,
  range: DashboardRange | null,
  override: boolean,
  bucketOverride?: Bucket | null,
): RunBody {
  const body: RunBody = {};
  if (tileFromDashboard(def, override)) {
    if (range === null) {
      body.range = null;
    } else {
      const field = def.range?.field ?? RECEIVED;
      body.range = range.last ? { field, last: range.last } : { field, from: range.from ?? null, to: range.to ?? null };
    }
  }
  if (bucketOverride && def.groupBy?.bucket) {
    body.bucket = bucketOverride;
  }
  return body;
}

// rangeText names a dashboard range in words, for a tile: "all time", "last 7 days" or the two times.
export function rangeText(r: DashboardRange | null): string {
  if (r === null) return "all time";
  if (r.last) return `last ${r.last.n} ${r.last.unit}${r.last.n === 1 ? "" : "s"}`;
  const from = r.from ? formatReceived(r.from) : "the start";
  const to = r.to ? formatReceived(r.to) : "now";
  return `${from} to ${to}`;
}

function lastDurationMs(last: LastRange): number {
  const unitMs: Record<RangeUnit, number> = {
    minute: 60_000,
    hour: 3_600_000,
    day: 86_400_000,
    week: 7 * 86_400_000,
    month: 30 * 86_400_000,
  };
  return last.n * unitMs[last.unit];
}

// previousWindow computes the immediately preceding period of equal length for a KPI delta comparison.
export function previousWindow(
  def: ReportDef,
  dashRange: DashboardRange | null,
  override: boolean,
  nowIso: string,
): { range: RangeDef; label: string } | null {
  const effective = tileFromDashboard(def, override)
    ? dashRange
    : def.range && !def.range.follow
      ? { last: def.range.last, from: def.range.from, to: def.range.to }
      : null;
  if (!effective) return null;
  const field = def.range?.field ?? RECEIVED;
  const nowMs = Date.parse(nowIso);
  if (Number.isNaN(nowMs)) return null;

  if (effective.last) {
    const span = lastDurationMs(effective.last);
    const toMs = nowMs - span;
    const fromMs = toMs - span;
    return {
      range: { field, from: new Date(fromMs).toISOString(), to: new Date(toMs).toISOString() },
      label: `previous ${effective.last.n} ${effective.last.unit}${effective.last.n === 1 ? "" : "s"}`,
    };
  }
  if (effective.from && effective.to) {
    const fromMs = Date.parse(effective.from);
    const toMs = Date.parse(effective.to);
    if (Number.isNaN(fromMs) || Number.isNaN(toMs) || toMs <= fromMs) return null;
    const span = toMs - fromMs;
    return {
      range: { field, from: new Date(fromMs - span).toISOString(), to: new Date(fromMs).toISOString() },
      label: "previous period",
    };
  }
  return null;
}

// compareValues formats a period-over-period percentage delta between current and previous values.
export function compareValues(
  current: string | null,
  previous: string | null,
): { text: string; tone: "up" | "down" | "flat" } | null {
  if (current === null || previous === null) return null;
  const cur = Number(current);
  const prev = Number(previous);
  if (!Number.isFinite(cur) || !Number.isFinite(prev) || prev === 0) return null;
  const pct = ((cur - prev) / Math.abs(prev)) * 100;
  if (Math.abs(pct) < 0.05) return { text: "0.0%", tone: "flat" };
  return {
    text: `${pct > 0 ? "↑" : "↓"} ${Math.abs(pct).toFixed(1)}%`,
    tone: pct > 0 ? "up" : "down",
  };
}
