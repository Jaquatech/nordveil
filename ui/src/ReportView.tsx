import { useEffect, useState } from "react";
import { api, errorText, type Api, type Bucket, type RunBody, type SavedDashboard, type SavedReport } from "./api";
import { ErrorText } from "./common";
import { choiceFromReportRange, choiceRange, REFRESH_OPTIONS, type RangeChoice } from "./dashboardModel";
import { RangePicker } from "./RangePicker";
import { RECEIVED } from "./reportModel";
import { savedView } from "./ReportOutput";
import { ReportPreview } from "./ReportPreview";
import { canBuild, useSession } from "./session";

const BUCKET_OPTIONS: { value: Bucket; label: string }[] = [
  { value: "day", label: "Daily" },
  { value: "week", label: "Weekly" },
  { value: "month", label: "Monthly" },
  { value: "year", label: "Yearly" },
];

// ReportView shows one saved report read only for every role, with in-place date range / bucket / refresh
// controls for this visit and quick jump pills to any dashboards that include this report.
export function ReportView({ id }: { id: number }) {
  const build = canBuild(useSession().role);
  const [report, setReport] = useState<SavedReport | null>(null);
  const [apis, setApis] = useState<Api[]>([]);
  const [dashboards, setDashboards] = useState<SavedDashboard[]>([]);
  const [loadError, setLoadError] = useState("");
  const [choice, setChoice] = useState<RangeChoice>({ kind: "all" });
  const [rangeEdited, setRangeEdited] = useState(false);
  const [bucketOverride, setBucketOverride] = useState<Bucket | null>(null);
  const [refreshSeconds, setRefreshSeconds] = useState(0);
  const [reloadTick, setReloadTick] = useState(0);

  useEffect(() => {
    let current = true;
    Promise.all([api.listReports(), api.listApis(), api.listDashboards()]).then(
      ([reports, list, dashList]) => {
        if (!current) return;
        const found = reports.find((r) => r.id === id);
        if (found) {
          setReport(found);
          setChoice(choiceFromReportRange(found.definition.range));
          setRangeEdited(false);
          setBucketOverride(null);
          setRefreshSeconds(0);
        } else {
          setLoadError("No report with this id.");
        }
        setApis(list);
        setDashboards(dashList);
      },
      (err: unknown) => {
        if (current) setLoadError(errorText(err));
      },
    );
    return () => {
      current = false;
    };
  }, [id]);

  if (loadError) {
    return (
      <>
        <header className="page-head">
          <div>
            <h1>Report</h1>
          </div>
        </header>
        <ErrorText message={loadError} />
        <p>
          <a className="btn quiet small" href="#/reports">Back to reports</a>
        </p>
      </>
    );
  }
  if (report === null) return <p className="hint">Loading…</p>;

  const usedIn = dashboards.filter((d) =>
    d.definition.tiles.some((t) => t.kind !== "feed" && t.reportId === id),
  );
  const baseView = savedView(report.name, report.definition, apis);
  const activeBucket = baseView.bucket !== null && bucketOverride ? bucketOverride : baseView.bucket;
  const view = activeBucket !== baseView.bucket ? { ...baseView, bucket: activeBucket } : baseView;

  const targetApi = apis.find((a) => a.slug === report.definition.api);
  const rangeField =
    report.definition.range?.field ||
    targetApi?.releasedFields?.find((f) => f.reportable && f.type === "datetime")?.name ||
    RECEIVED;

  const body: RunBody = {};
  if (rangeEdited) {
    const resolved = choiceRange(choice);
    body.range =
      resolved === null
        ? null
        : resolved.last
          ? { field: rangeField, last: resolved.last }
          : { field: rangeField, from: resolved.from ?? null, to: resolved.to ?? null };
  }
  if (bucketOverride && baseView.bucket !== null) {
    body.bucket = bucketOverride;
  }

  return (
    <div className="dash-page">
      {usedIn.length > 0 && (
        <nav className="dash-tabs" aria-label="Used in dashboards">
          <span className="hint">Used in:</span>
          {usedIn.map((d) => (
            <a key={d.id} className="dash-tab" href={`#/dashboards/${d.id}`}>
              {d.name} ↗
            </a>
          ))}
        </nav>
      )}
      <header className="page-head dash-head">
        <div>
          <h1>{report.name}</h1>
          {refreshSeconds > 0 && (
            <div className="dash-sub">
              <span className="live-pill">
                <i aria-hidden="true" />
                Live
              </span>
            </div>
          )}
        </div>
        <div className="dash-controls">
          <RangePicker
            choice={choice}
            onChoice={(next) => {
              setChoice(next);
              setRangeEdited(true);
            }}
          />
          {baseView.bucket !== null && (
            <label className="field">
              <span>Grouping</span>
              <select
                value={activeBucket ?? "day"}
                onChange={(e) => setBucketOverride(e.target.value as Bucket)}
              >
                {BUCKET_OPTIONS.map((b) => (
                  <option key={b.value} value={b.value}>
                    {b.label}
                  </option>
                ))}
              </select>
            </label>
          )}
          <label className="field">
            <span>Refresh</span>
            <select value={refreshSeconds} onChange={(e) => setRefreshSeconds(Number(e.target.value))}>
              {REFRESH_OPTIONS.map((o) => (
                <option key={o.value} value={o.value}>
                  {o.label}
                </option>
              ))}
            </select>
          </label>
          <button className="btn quiet" onClick={() => setReloadTick((n) => n + 1)}>
            Refresh now
          </button>
          {build && (
            <a className="btn quiet" href={`#/reports/${id}/edit`}>
              Edit
            </a>
          )}
        </div>
      </header>
      <ReportPreview
        query={`${id}:${reloadTick}:${JSON.stringify(body)}`}
        load={(signal) => api.runSavedReport(id, body, signal)}
        everyMs={refreshSeconds * 1000}
        view={view}
        reportName={report.name}
      />
    </div>
  );
}
