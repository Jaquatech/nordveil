import { useEffect, useState } from "react";
import { api, errorText, type Api, type MeasureOp, type SavedDashboard, type SavedReport } from "./api";
import { ErrorText, go, notifyNav } from "./common";
import { knownGroups } from "./groupModel";
import { ReportControls } from "./ReportControls";
import type { PreviewView } from "./ReportOutput";
import { ReportPreview } from "./ReportPreview";
import {
  buildDef,
  effectiveChart,
  fieldLabel,
  findField,
  formFromDef,
  newForm,
  RECEIVED,
  reportFields,
  type Form,
} from "./reportModel";

const DEFAULT_EVERY_MS = 30_000;

const OPERATION: Record<MeasureOp, string> = {
  count: "Count of records",
  sum: "Sum",
  avg: "Average",
  min: "Minimum",
  max: "Maximum",
};

// ReportEditor builds one report: controls on the left, the live preview on the right. id is null for a new report.
export function ReportEditor({ id }: { id: number | null }) {
  const [apis, setApis] = useState<Api[] | null>(null);
  const [reports, setReports] = useState<SavedReport[]>([]);
  const [dashboards, setDashboards] = useState<SavedDashboard[]>([]);
  const [form, setForm] = useState<Form | null>(null);
  const [loadError, setLoadError] = useState("");
  const [auto, setAuto] = useState(false);
  const [everyMs, setEveryMs] = useState(DEFAULT_EVERY_MS);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [status, setStatus] = useState("");
  const [confirming, setConfirming] = useState(false);

  useEffect(() => {
    let current = true;
    Promise.all([api.listApis(), api.listReports(), api.listDashboards()]).then(
      ([list, savedReports, savedDashboards]) => {
        if (!current) return;
        setApis(list);
        setReports(savedReports);
        setDashboards(savedDashboards);
        if (id === null) {
          setForm(newForm(list));
          return;
        }
        const found = savedReports.find((r) => r.id === id);
        if (!found) {
          setLoadError("No report with this id.");
          return;
        }
        const fields = reportFields(list.find((a) => a.slug === found.definition.api));
        setForm(formFromDef(found.name, found.definition, fields));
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
  if (apis === null || form === null) return <p className="hint">Loading…</p>;

  const fields = reportFields(apis.find((a) => a.slug === form.api));
  const def = buildDef(form, fields);
  // A following range has no dashboard here, so the preview and its CSV use all time. The saved report keeps it.
  const shown = def !== null && def.range?.follow ? { ...def, range: null } : def;
  // The JSON text is the run key: the preview runs again only when the definition really changes.
  const query = shown === null ? null : JSON.stringify(shown);
  const run = shown === null ? null : (signal: AbortSignal) => api.runReport(shown, signal);
  const name = form.name.trim();
  const group = findField(fields, form.group) ?? null;
  const measure = findField(fields, form.measure);
  const view: PreviewView = {
    title: `${form.op === "count" ? OPERATION.count : `${OPERATION[form.op]} of ${measure ? fieldLabel(measure) : ""}`}${
      group ? ` by ${fieldLabel(group)}` : ""
    }`,
    op: form.op,
    group,
    bucket: group?.type === "datetime" ? form.bucket : null,
    chart: effectiveChart(form, fields),
    fields: fields.filter((f) => f.name !== RECEIVED),
  };

  async function save() {
    if (!form || def === null || name === "") return;
    setBusy(true);
    setError("");
    setStatus("");
    try {
      if (id === null) {
        const created = await api.createReport(name, def);
        notifyNav();
        go(`#/reports/${created.id}`);
      } else {
        await api.updateReport(id, name, def);
        notifyNav();
        setStatus("Changes saved.");
      }
    } catch (err) {
      setError(errorText(err));
    } finally {
      setBusy(false);
    }
  }

  async function remove() {
    if (id === null) return;
    setBusy(true);
    setError("");
    try {
      await api.deleteReport(id);
      notifyNav();
      go("#/reports");
    } catch (err) {
      setError(errorText(err));
      setBusy(false);
      setConfirming(false);
    }
  }

  return (
    <>
      <header className="page-head">
        <div>
          <h1>{id === null ? "New report" : name || "Report"}</h1>
        </div>
        {id !== null && (
          <div className="actions">
            <a className="btn quiet" href={`#/reports/${id}`}>
              View report
            </a>
          </div>
        )}
      </header>
      <ErrorText message={error} />
      <div className="editor">
        <section className="panel">
          <ReportControls
            form={form}
            apis={apis}
            fields={fields}
            groups={knownGroups(reports, dashboards, apis)}
            auto={auto}
            everyMs={everyMs}
            onChange={setForm}
            onAuto={setAuto}
            onEvery={setEveryMs}
          />
          <div className="actions">
            <button className="btn" disabled={busy || def === null || name === ""} onClick={save}>
              {id === null ? "Save report" : "Save changes"}
            </button>
            {status && <span className="badge live">{status}</span>}
            {id !== null && !confirming && (
              <button className="linkbtn" disabled={busy} onClick={() => setConfirming(true)}>
                Delete report
              </button>
            )}
            {id !== null && confirming && (
              <div className="actions">
                <span>Delete this report?</span>
                <button className="btn small" disabled={busy} onClick={remove}>
                  Delete
                </button>
                <button className="btn quiet small" disabled={busy} onClick={() => setConfirming(false)}>
                  Cancel
                </button>
              </div>
            )}
          </div>
        </section>
        <ReportPreview query={query} load={run} everyMs={auto ? everyMs : 0} view={view} reportName={form.name} />
      </div>
    </>
  );
}
