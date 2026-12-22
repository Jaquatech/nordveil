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
  name?: string;
  role: Role;
}

export interface UserRow {
  id: number;
  username: string;
  name: string;
  role: Role;
  createdAt: string;
}

export function displayNameOf(u: { username: string; name?: string }): string {
  const n = u.name?.trim();
  return n ? n : u.username;
}

export function initialsOf(u: { username: string; name?: string }): string {
  const label = displayNameOf(u).trim();
  const parts = label.split(/\s+/).filter(Boolean);
  if (parts.length >= 2) return (parts[0][0] + parts[1][0]).toUpperCase();
  return label.charAt(0).toUpperCase() || "?";
}

// ImportItem is what an import does with one entry of a configuration file.
export interface ImportItem {
  type: string;
  name: string;
  api?: string;
  action: "add" | "skip" | "invalid";
  note?: string;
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
  exportConfig: () => request<unknown>("GET", "/api/config/export"),
  importConfig: (pack: unknown, apply: boolean) =>
    request<{ applied: boolean; items: ImportItem[] }>("POST", "/api/config/import", { apply, package: pack }),
  me: () => request<Account>("GET", "/api/auth/me"),
  login: (username: string, password: string) =>
    request<Account>("POST", "/api/auth/login", { username, password }),
  logout: () => request<void>("POST", "/api/auth/logout"),
  updateProfile: (name: string) => request<Account>("POST", "/api/auth/profile", { name }),
  changePassword: (currentPassword: string, newPassword: string) =>
    request<void>("POST", "/api/auth/password", { currentPassword, newPassword }),
  async listUsers(): Promise<UserRow[]> {
    return (await request<{ users: UserRow[] }>("GET", "/api/users")).users;
  },
  createUser: (input: { username: string; name?: string; password: string; role: Role }) =>
    request<UserRow>("POST", "/api/users", input),
  updateUser: (id: number, input: { name?: string; role?: Role; password?: string }) =>
    request<UserRow>("PUT", `/api/users/${id}`, input),
  deleteUser: (id: number) => request<void>("DELETE", `/api/users/${id}`),
  // Admin documentation, changelog and system metadata (admin only).
  async listDocs(): Promise<DocSummary[]> {
    return (await request<{ docs: DocSummary[] }>("GET", "/api/docs")).docs;
  },
  getDoc: (name: string) => request<DocDetail>("GET", `/api/docs/${enc(name)}`),
  getChangelog: () => request<{ markdown: string }>("GET", "/api/changelog"),
  getSystem: () => request<SystemInfo>("GET", "/api/system"),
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
  dashboardFeed: (
    body: { api?: string; tz?: string; range?: DashboardRange | null; limit?: number },
    signal?: AbortSignal,
  ) => request<FeedResult>("POST", "/api/dashboards/feed", body, signal),
  deleteDashboard: (id: number) => request<void>("DELETE", `/api/dashboards/${id}`),
  // The anonymization check. Saved runs and labels are readable by every role (counts only); running checks,
  // templates and anonRecords (stored messages) are admin only.
  runAnon: (body: AnonDef | AnonTemplateRun, signal?: AbortSignal) =>
    request<AnonResult>("POST", "/api/anon/run", body, signal),
  anonRecords: (body: AnonRecordsBody, signal?: AbortSignal) =>
    request<{ total: number; records: AnonRecord[] }>("POST", "/api/anon/records", body, signal),
  anonLabels: () => request<HysCatalogue>("GET", "/api/anon/labels"),
  async listAnonTemplates(): Promise<AnonTemplate[]> {
    return (await request<{ templates: AnonTemplate[] }>("GET", "/api/anon/templates")).templates;
  },
  createAnonTemplate: (name: string, definition: AnonDef) =>
    request<AnonTemplate>("POST", "/api/anon/templates", { name, definition }),
  updateAnonTemplate: (id: number, name: string, definition: AnonDef) =>
    request<AnonTemplate>("PUT", `/api/anon/templates/${id}`, { name, definition }),
  deleteAnonTemplate: (id: number) => request<void>("DELETE", `/api/anon/templates/${id}`),
  async listAnonRuns(): Promise<AnonRunSummary[]> {
    return (await request<{ results: AnonRunSummary[] }>("GET", "/api/anon/runs")).results;
  },
  saveAnonRun: (name: string, templateId: number | null, definition: AnonDef) =>
    request<{ id: number }>("POST", "/api/anon/runs", { name, templateId, definition }),
  getAnonRun: (id: number) => request<AnonSaved>("GET", `/api/anon/runs/${id}`),
  deleteAnonRun: (id: number) => request<void>("DELETE", `/api/anon/runs/${id}`),
  // The data quality check. Saved runs are readable by every role (counts only); running checks, templates,
  // dqSuggest and dqRecords (stored records) are admin only.
  runDq: (body: DqDef, signal?: AbortSignal) => request<DqResult>("POST", "/api/dq/run", body, signal),
  dqRecords: (body: DqRecordsBody, signal?: AbortSignal) =>
    request<{ total: number; records: DqRecord[] }>("POST", "/api/dq/records", body, signal),
  async dqSuggest(slug: string, signal?: AbortSignal): Promise<Record<string, DqRule>> {
    return (await request<{ rules: Record<string, DqRule> }>("POST", "/api/dq/suggest", { api: slug }, signal)).rules;
  },
  async listDqTemplates(): Promise<DqTemplate[]> {
    return (await request<{ templates: DqTemplate[] }>("GET", "/api/dq/templates")).templates;
  },
  createDqTemplate: (name: string, definition: DqDef) =>
    request<DqTemplate>("POST", "/api/dq/templates", { name, definition }),
  updateDqTemplate: (id: number, name: string, definition: DqDef) =>
    request<DqTemplate>("PUT", `/api/dq/templates/${id}`, { name, definition }),
  deleteDqTemplate: (id: number) => request<void>("DELETE", `/api/dq/templates/${id}`),
  async listDqRuns(): Promise<DqRunSummary[]> {
    return (await request<{ results: DqRunSummary[] }>("GET", "/api/dq/runs")).results;
  },
  saveDqRun: (name: string, templateId: number | null, definition: DqDef) =>
    request<{ id: number }>("POST", "/api/dq/runs", { name, templateId, definition }),
  getDqRun: (id: number) => request<DqSaved>("GET", `/api/dq/runs/${id}`),
  deleteDqRun: (id: number) => request<void>("DELETE", `/api/dq/runs/${id}`),
};

// Anonymization check. The shapes follow core/anon.go. A record is "ok" when a field holds only placeholder tags,
// "partial" with a tag and other text, "failed" with no tag, "missing" when absent, null or empty.
export type AnonStatus = "ok" | "partial" | "failed" | "missing";
export type AnonBucketName = "auto" | "hour" | "day" | "week" | "month";

export interface AnonCounts {
  ok: number;
  partial: number;
  failed: number;
  missing: number;
}

// AnonRange: null is all time; last is relative to the run; from and/or to is fixed. A resolved range has a to.
export interface AnonRange {
  last?: LastRange | null;
  from?: string | null;
  to?: string | null;
}

export interface AnonDef {
  api: string;
  fields: string[];
  range: AnonRange | null;
  bucket: AnonBucketName;
  tz: string;
  expect?: Record<string, string[]>; // per chosen field the tag types it should hold; absent is any
}

// AnonTemplateRun runs a template, changing only the api, range or bucket that are given.
export interface AnonTemplateRun {
  templateId: number;
  api?: string;
  range?: AnonRange | null;
  bucket?: AnonBucketName;
}

export interface AnonBucketRow {
  from: string;
  to: string;
  label: string;
  total: number;
  records: AnonCounts;
  fields: Record<string, AnonCounts>;
}

// AnonTagCount: in how many messages the values of a field hold a tag of the label. known is false for a label that
// is not in the HysHys catalogue. AnonLeak: in how many messages a failed or partly anonymized value matches the
// pattern of the detector of the label.
export interface AnonTagCount {
  label: string;
  messages: number;
  known: boolean;
}

export interface AnonLeak {
  label: string;
  messages: number;
}

// The three lists are missing from results saved before the HysHys rules.
export type AnonFieldResult = { name: string } & AnonCounts & {
    wrongLabel?: number;
    labels?: AnonTagCount[];
    leaks?: AnonLeak[];
  };

export interface AnonResult {
  definition: AnonDef;
  ranAt: string;
  total: number;
  records: AnonCounts;
  fields: AnonFieldResult[];
  bucket: Exclude<AnonBucketName, "auto">;
  series: AnonBucketRow[];
}

export interface AnonTemplate {
  id: number;
  name: string;
  api: string;
  definition: AnonDef;
  createdAt: string;
  updatedAt: string;
}

export interface AnonRunSummary {
  id: number;
  name: string;
  api: string;
  templateId: number | null;
  createdAt: string;
  total: number;
  records: AnonCounts;
}

export interface AnonSaved {
  id: number;
  name: string;
  api: string;
  templateId: number | null;
  createdAt: string;
  definition: AnonDef;
  result: AnonResult;
}

export interface AnonRecordsBody {
  definition: AnonDef;
  status: AnonStatus;
  field?: string;
  from?: string;
  to?: string;
  limit: number;
  offset: number;
}

// AnonRecordField: the status of a field, the tag labels in its value, and (failed or partial values) the personal
// data types that look present. checked: a check such as a checksum also passed; false is the pattern only.
export interface AnonRecordField {
  status: AnonStatus;
  labels: string[];
  detected: { label: string; checked: boolean }[];
}

export interface AnonRecord {
  id: string;
  receivedAt: string;
  status: AnonStatus;
  fields: Record<string, AnonRecordField>;
  data: unknown;
}

// The HysHys rule catalogue, as core/anon.go serves it (GET /api/anon/labels).
export interface HysRule {
  name: string;
  country: string;
  stage: string;
  defaultOn: boolean;
  confidence: string; // empty for a built-in rule
  check: string;
  pattern: string;
  keywords: string[];
}

export interface HysLabel {
  label: string;
  group: string;
  summary: string;
  usedFor: string;
  countries?: string[];
  defaultOn: boolean;
  rules: HysRule[];
}

export interface HysCatalogue {
  source: string;
  labels: HysLabel[];
}

// Data quality check. The shapes follow core/dq.go and core/dq_query.go. A value is "ok", "invalid" (a rule failed),
// "missing" (a required field is absent or empty) or "skipped" (only anonymization tags: no rule applies). A record
// is never "skipped".
export type DqStatus = "ok" | "invalid" | "missing" | "skipped";
export type DqRecordStatus = Exclude<DqStatus, "skipped">;

// DqRule: the rules of one field. Absent or false is no rule. notBefore is RFC 3339.
export interface DqRule {
  required?: boolean;
  type?: boolean;
  min?: number;
  max?: number;
  minLength?: number;
  maxLength?: number;
  pattern?: string;
  allowed?: string[];
  unique?: boolean;
  notFuture?: boolean;
  notBefore?: string;
}

export interface DqDef {
  api: string;
  rules: Record<string, DqRule>;
  range: AnonRange | null;
  bucket: AnonBucketName;
  tz: string;
}

export interface DqCounts {
  ok: number;
  invalid: number;
  missing: number;
}

export type DqFieldCounts = DqCounts & { skipped: number };

// checks: how many values failed each check; checks without a failure are left out.
export type DqFieldResult = { name: string; checks: Record<string, number> } & DqFieldCounts;

export interface DqBucketRow {
  from: string;
  to: string;
  label: string;
  total: number;
  records: DqCounts;
  fields: Record<string, DqFieldCounts>;
}

export interface DqResult {
  definition: DqDef;
  ranAt: string;
  total: number;
  records: DqCounts;
  fields: DqFieldResult[];
  bucket: Exclude<AnonBucketName, "auto">;
  series: DqBucketRow[];
}

export interface DqTemplate {
  id: number;
  name: string;
  api: string;
  definition: DqDef;
  createdAt: string;
  updatedAt: string;
}

export interface DqRunSummary {
  id: number;
  name: string;
  api: string;
  templateId: number | null;
  createdAt: string;
  total: number;
  records: DqCounts;
}

export interface DqSaved {
  id: number;
  name: string;
  api: string;
  templateId: number | null;
  createdAt: string;
  definition: DqDef;
  result: DqResult;
}

export interface DqRecordsBody {
  definition: DqDef;
  status: DqRecordStatus;
  field?: string;
  from?: string;
  to?: string;
  limit: number;
  offset: number;
}

export interface DqRecord {
  id: string;
  receivedAt: string;
  status: DqRecordStatus;
  fields: Record<string, { status: DqStatus; checks: string[] }>;
  data: unknown;
}

// Dashboards. The shapes follow core/dashboards.go and core/feed.go.
export type TileWidth = "quarter" | "third" | "half" | "two-thirds" | "full";
export type TileAccent = "blue" | "green" | "violet" | "aurora";
export type TileKind = "report" | "feed";

export interface DashboardTile {
  kind?: TileKind; // undefined or "report" = saved report; "feed" = live incoming records
  reportId?: number;
  api?: string; // optional API slug for "feed" ("" or undefined = all released APIs)
  width: TileWidth;
  accent?: TileAccent;
}

export interface FeedField {
  name: string;
  value: string;
}

export interface FeedItem {
  api: string;
  apiName: string;
  receivedAt: string;
  summary: FeedField[];
  tags: string[];
}

export interface FeedResult {
  items: FeedItem[];
  ranAt: string;
}

// DashboardRange is the saved date range of a dashboard: last (relative, counted from each run) or from and/or to
// (RFC 3339). null is all time. override applies it to every report, not only the reports that follow it.
export interface DashboardRange {
  last?: LastRange | null;
  from?: string | null;
  to?: string | null;
}

export interface DashboardDef {
  group?: string;
  description?: string;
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
export type ChartKind = "bar" | "line" | "donut" | "table" | "number";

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
  group?: string;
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
  bucket?: Bucket;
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

// Admin docs, version history and system information.
export interface DocSummary {
  name: string;
  title: string;
}

export interface DocDetail {
  name: string;
  title: string;
  markdown: string;
}

export interface BuildInfo {
  name: string;
  version: string;
  commit: string;
  built: string;
  goVersion: string;
}

export interface AgentStatus {
  reachable: boolean;
  name?: string;
  version?: string;
  commit?: string;
  built?: string;
  goVersion?: string;
  releasedApis?: number;
  error?: string;
}

export interface SystemCounts {
  apis: number;
  releasedApis: number;
  reports: number;
  dashboards: number;
  users: number;
  anonTemplates: number;
  anonRuns: number;
  dqTemplates: number;
  dqRuns: number;
}

export interface SystemRuntime {
  coreListen: string;
  agentHost: string;
  clickhouseHost: string;
  cookieSecure: boolean;
  hyshysCatalogue: string;
  postgresVersion: string;
  postgresBytes: number;
  clickhouseVersion: string;
  clickhouseBytes: number;
  clickhouseRecords: number;
  counts?: SystemCounts;
}

export interface LicenseCount {
  license: string;
  count: number;
}

export interface NpmPackage {
  name: string;
  version: string;
  license: string;
  scope: string;
}

export interface GoModule {
  name: string;
  version: string;
  indirect: boolean;
}

export interface SystemInfo {
  core: BuildInfo;
  ui: BuildInfo;
  agent: AgentStatus;
  runtime: SystemRuntime;
  packages: {
    summary: LicenseCount[];
    npm: NpmPackage[];
    go: GoModule[];
  };
}
