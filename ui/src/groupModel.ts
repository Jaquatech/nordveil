import type { Api, SavedDashboard, SavedReport } from "./api";

// Helpers for grouping dashboards, reports, and saved check runs in the user-side sidebar and list pages.

export function apiDisplayName(slug: string, apis: Api[]): string {
  return apis.find((a) => a.slug === slug)?.name ?? slug;
}

export function effectiveReportGroup(report: SavedReport, apis: Api[]): string {
  const explicit = report.definition.group?.trim();
  if (explicit) return explicit;
  return apiDisplayName(report.definition.api, apis) || "General";
}

export function effectiveDashboardGroup(dash: SavedDashboard, reports: SavedReport[], apis: Api[]): string {
  const explicit = dash.definition.group?.trim();
  if (explicit) return explicit;
  const slugs = new Set<string>();
  for (const tile of dash.definition.tiles) {
    if (tile.kind === "feed") {
      if (tile.api) slugs.add(tile.api);
    } else {
      const report = reports.find((r) => r.id === tile.reportId);
      if (report?.definition.api) slugs.add(report.definition.api);
    }
  }
  if (slugs.size === 1) {
    const [only] = slugs;
    return apiDisplayName(only, apis) || "General";
  }
  return "General";
}

// knownGroups returns sorted unique group names from existing reports, dashboards, and released API names.
export function knownGroups(reports: SavedReport[], dashboards: SavedDashboard[], apis: Api[]): string[] {
  const set = new Set<string>();
  for (const a of apis) {
    if (a.releasedFields !== null && a.name.trim()) set.add(a.name.trim());
  }
  for (const r of reports) {
    const g = r.definition.group?.trim();
    if (g) set.add(g);
  }
  for (const d of dashboards) {
    const g = d.definition.group?.trim();
    if (g) set.add(g);
  }
  return [...set].sort((a, b) => a.localeCompare(b));
}

// groupByLabel groups items into a sorted array of { group, items } buckets.
export function groupByLabel<T>(items: T[], labelOf: (item: T) => string): { group: string; items: T[] }[] {
  const map = new Map<string, T[]>();
  for (const item of items) {
    const label = labelOf(item) || "General";
    const bucket = map.get(label);
    if (bucket) bucket.push(item);
    else map.set(label, [item]);
  }
  return [...map.entries()]
    .sort(([a], [b]) => a.localeCompare(b))
    .map(([group, list]) => ({ group, items: list }));
}
