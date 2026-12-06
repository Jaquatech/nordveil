// Client for core's JSON API. Same origin: the session cookie is set and sent by the browser, never read here.
// Nothing is kept in storage. Passwords and tokens exist only in component state.

export type FieldType = "string" | "number" | "integer" | "boolean" | "datetime" | "decimal";

export interface Field {
  name: string;
  type: FieldType;
  required: boolean;
  reportable: boolean;
  decimals?: number; // decimal fields only: 0 to 6
}

export interface Api {
  slug: string;
  name: string;
  fields: Field[];
  schemaVersion: number;
  releasedFields: Field[] | null;
  unreleasedChanges: boolean;
}

export interface ClientToken {
  id: number;
  label: string;
  createdAt: string;
}

export interface StoredRecord {
  id: string;
  receivedAt: string;
  schemaVersion: number;
  taggedFields: string[] | null;
  data: Record<string, unknown>;
}

// Roles. An admin manages APIs, users and everything else; a reporter builds reports and dashboards; a viewer
// only looks at dashboards and saved reports.
export type Role = "admin" | "reporter" | "viewer";

// Account is who is signed in, as core reports it.
export interface Account {
  username: string;
  role: Role;
}

export interface UserRow {
  id: number;
  username: string;
  role: Role;
  createdAt: string;
}

export class ApiError extends Error {
  readonly status: number;

  constructor(message: string, status: number) {
    super(message);
    this.name = "ApiError";
    this.status = status;
  }
}

let onUnauthorized: (() => void) | null = null;

// setUnauthorizedHandler sets what happens when a call other than sign-in gets 401.
export function setUnauthorizedHandler(handler: (() => void) | null): void {
  onUnauthorized = handler;
}

// errorText is the message to show for a failed call.
export function errorText(err: unknown): string {
  return err instanceof Error ? err.message : "Something went wrong.";
}

async function request<T>(method: string, path: string, body?: unknown, signal?: AbortSignal): Promise<T> {
  const headers: Record<string, string> = { "X-Nordveil": "1" };
  if (body !== undefined) headers["Content-Type"] = "application/json";
  const res = await fetch(path, {
    method,
    headers,
    body: body === undefined ? undefined : JSON.stringify(body),
    credentials: "same-origin",
    signal,
  });
  if (res.status === 204) return undefined as T;
  const data: unknown = await res.json().catch(() => null);
  if (!res.ok) {
    if (res.status === 401 && path !== "/api/auth/login") onUnauthorized?.();
    const message =
      data !== null && typeof data === "object" && "error" in data && typeof data.error === "string"
        ? data.error
        : `Request failed (${res.status}).`;
    throw new ApiError(message, res.status);
  }
  return data as T;
}

const enc = encodeURIComponent;

export const api = {
  me: () => request<Account>("GET", "/api/auth/me"),
  login: (username: string, password: string) =>
    request<Account>("POST", "/api/auth/login", { username, password }),
  logout: () => request<void>("POST", "/api/auth/logout"),
  changePassword: (currentPassword: string, newPassword: string) =>
    request<void>("POST", "/api/auth/password", { currentPassword, newPassword }),
  async listUsers(): Promise<UserRow[]> {
    return (await request<{ users: UserRow[] }>("GET", "/api/users")).users;
  },
  createUser: (input: { username: string; password: string; role: Role }) =>
    request<UserRow>("POST", "/api/users", input),
  updateUser: (id: number, input: { role?: Role; password?: string }) =>
    request<UserRow>("PUT", `/api/users/${id}`, input),
  deleteUser: (id: number) => request<void>("DELETE", `/api/users/${id}`),
  async listApis(): Promise<Api[]> {
    return (await request<{ apis: Api[] }>("GET", "/api/apis")).apis;
  },
  createApi: (input: { slug: string; name: string; fields: Field[] }) => request<Api>("POST", "/api/apis", input),
  updateApi: (slug: string, input: { name: string; fields: Field[] }) =>
    request<Api>("PUT", `/api/apis/${enc(slug)}`, input),
  deleteApi: (slug: string) => request<void>("DELETE", `/api/apis/${enc(slug)}`),
  release: (slug: string) => request<{ schemaVersion: number }>("POST", `/api/apis/${enc(slug)}/release`),
  async listTokens(slug: string): Promise<ClientToken[]> {
    return (await request<{ tokens: ClientToken[] }>("GET", `/api/apis/${enc(slug)}/tokens`)).tokens;
  },
  createToken: (slug: string, label: string) =>
    request<{ token: string }>("POST", `/api/apis/${enc(slug)}/tokens`, { label }),
  revokeToken: (slug: string, id: number) => request<void>("DELETE", `/api/apis/${enc(slug)}/tokens/${id}`),
  async records(slug: string, limit: number, signal?: AbortSignal): Promise<StoredRecord[]> {
    const res = await request<{ records: StoredRecord[] }>(
      "GET",
      `/api/apis/${enc(slug)}/records?limit=${limit}`,
      undefined,
      signal,
    );
    return res.records;
  },
  // quality: the data quality of an API over a window of days (0 is all time). Counts only, no record value.
  quality: (slug: string, days: number, signal?: AbortSignal) =>
    request<QualityReport>("GET", `/api/apis/${enc(slug)}/quality?days=${days}`, undefined, signal),
  async listReports(): Promise<SavedReport[]> {
    return (await request<{ reports: SavedReport[] }>("GET", "/api/reports")).reports;
  },
  createReport: (name: string, definition: ReportDef) =>
    request<SavedReport>("POST", "/api/reports", { name, definition }),
  updateReport: (id: number, name: string, definition: ReportDef) =>
    request<SavedReport>("PUT", `/api/reports/${id}`, { name, definition }),
  deleteReport: (id: number) => request<void>("DELETE", `/api/reports/${id}`),
  runReport: (definition: ReportDef, signal?: AbortSignal) =>
    request<ReportResult>("POST", "/api/reports/query", definition, signal),
  // runSavedReport runs a saved report as it is saved. Only tz and range in the body change it for this run.
  runSavedReport: (id: number, body: RunBody, signal?: AbortSignal) =>
    request<ReportResult>("POST", `/api/reports/${id}/run`, body, signal),
  async listDashboards(): Promise<SavedDashboard[]> {
    return (await request<{ dashboards: SavedDashboard[] }>("GET", "/api/dashboards")).dashboards;
  },
  getDashboard: (id: number) => request<SavedDashboard>("GET", `/api/dashboards/${id}`),
  createDashboard: (name: string, definition: DashboardDef) =>
    request<SavedDashboard>("POST", "/api/dashboards", { name, definition }),
  updateDashboard: (id: number, name: string, definition: DashboardDef) =>
    request<SavedDashboard>("PUT", `/api/dashboards/${id}`, { name, definition }),
  deleteDashboard: (id: number) => request<void>("DELETE", `/api/dashboards/${id}`),
};

// Data quality. The shapes follow core/quality.go. Counts and percentages only, never a record value.
export interface QualityField {
  name: string;
  declared: boolean;
  type: string; // empty for a field the schema does not declare
  required: boolean;
  present: number;
  missing: number;
  nulls: number;
  invalid: number;
  anonymized: number;
  pii: { email: number; personalId: number; phone: number; iban: number };
}

export interface QualityReport {
  records: number;
  anonymizedRecords: number;
  fields: QualityField[];
  completeness: number | null; // percent; null when there is nothing to measure
  validity: number | null; // percent; null when there is nothing to measure
  privacy: "pass" | "fail" | "no data";
  truncated: boolean;
  ranAt: string;
}

// Dashboards. The shapes follow core/dashboards.go.
export type TileWidth = "half" | "full";

export interface DashboardTile {
  reportId: number;
  width: TileWidth;
}

// DashboardRange is the saved date range of a dashboard: last (relative, counted from each run) or from and/or to
// (RFC 3339). null is all time. override applies it to every report, not only the reports that follow it.
export interface DashboardRange {
  last?: LastRange | null;
  from?: string | null;
  to?: string | null;
}

export interface DashboardDef {
  refreshSeconds: number; // 0 is off
  range: DashboardRange | null;
  override: boolean;
  tiles: DashboardTile[];
}

export interface SavedDashboard {
  id: number;
  name: string;
  definition: DashboardDef;
  updatedAt: string;
}

// Reports. The shapes follow core/report_query.go and core/reports.go.
export type MeasureOp = "count" | "sum" | "avg" | "min" | "max";
export type Bucket = "day" | "week" | "month" | "year";
export type FilterOp = "eq" | "ne" | "in" | "gte" | "lte";
export type ChartKind = "bar" | "line" | "table" | "number";

export type RangeUnit = "minute" | "hour" | "day" | "week" | "month";

// LastRange is "the last n units", counted from each run.
export interface LastRange {
  n: number;
  unit: RangeUnit;
}

// RangeDef is a report's date range: one mode, fixed (from and/or to), last, or follow (the dashboard's range).
export interface RangeDef {
  field: string;
  from?: string | null;
  to?: string | null;
  last?: LastRange | null;
  follow?: boolean;
}

export interface ReportDef {
  api: string;
  tz: string;
  measure: { op: MeasureOp; field: string };
  groupBy: { field: string; bucket?: Bucket } | null;
  filters: { field: string; op: FilterOp; values: string[] }[];
  range: RangeDef | null;
  chart: ChartKind;
}

export interface SavedReport {
  id: number;
  name: string;
  definition: ReportDef;
  updatedAt: string;
}

// RunBody is what a saved report run may change. Absent keeps the saved value; range null removes it.
export interface RunBody {
  tz?: string;
  range?: RangeDef | null;
}

export interface ReportRow {
  key: string;
  value: string | null;
  count: number;
}

export interface ReportResult {
  rows: ReportRow[];
  total: { value: string | null; count: number };
  excludedTagged: number;
  skipped: number;
  truncated: boolean;
  decimals: number | null;
  ranAt: string;
  sample: { receivedAt: string; values: Record<string, string> }[];
}
