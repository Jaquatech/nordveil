import { useEffect, useState } from "react";
import { api, errorText, type Api, type SavedReport } from "./api";
import { ErrorText } from "./common";
import { savedView } from "./ReportOutput";
import { ReportPreview } from "./ReportPreview";
import { canBuild, useSession } from "./session";

// ReportView shows one saved report as it is saved, read only, for every role. Builders see an Edit button.
// It runs through the saved report's run route, so a viewer gets the aggregates and no sample records.
export function ReportView({ id }: { id: number }) {
  const build = canBuild(useSession().role);
  const [report, setReport] = useState<SavedReport | null>(null);
  const [apis, setApis] = useState<Api[]>([]);
  const [loadError, setLoadError] = useState("");

  useEffect(() => {
    let current = true;
    Promise.all([api.listReports(), api.listApis()]).then(
      ([reports, list]) => {
        if (!current) return;
        const found = reports.find((r) => r.id === id);
        if (found) setReport(found);
        else setLoadError("No report with this id.");
        setApis(list);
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

  return (
    <>
      <header className="page-head">
        <div>
          <h1>{report.name}</h1>
        </div>
        {build && (
          <div className="actions">
            <a className="btn quiet small" href={`#/reports/${id}/edit`}>
              Edit
            </a>
          </div>
        )}
      </header>
      <ReportPreview
        query={String(id)}
        load={(signal) => api.runSavedReport(id, {}, signal)}
        everyMs={0}
        view={savedView(report.name, report.definition, apis)}
        reportName={report.name}
      />
    </>
  );
}
