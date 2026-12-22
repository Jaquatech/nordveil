import { useEffect, useRef, useState } from "react";
import { api, errorText, type Api, type AnonResult as Result } from "./api";
import { AnonControls } from "./AnonControls";
import { AnonGuide } from "./AnonGuide";
import { AnonResult } from "./AnonResult";
import { AnonTagsButton } from "./AnonTagsButton";
import { buildAnonDef, declaredFields, formFromAnonDef, newAnonForm, preselectedFields, takeHandoff, type AnonForm } from "./anonModel";
import { ErrorText, go, notifyNav } from "./common";

// NamePrompt asks for a name inline, then saves.
export function NamePrompt({
  label,
  busy,
  onSave,
  onCancel,
}: {
  label: string;
  busy: boolean;
  onSave: (name: string) => void;
  onCancel: () => void;
}) {
  const [name, setName] = useState("");
  return (
    <div className="filter-row">
      <input aria-label={label} placeholder={label} value={name} maxLength={100} autoFocus onChange={(e) => setName(e.target.value)} />
      <button className="btn small" disabled={busy || name.trim() === ""} onClick={() => onSave(name.trim())}>
        Save
      </button>
      <button className="btn quiet small" disabled={busy} onClick={onCancel}>
        Cancel
      </button>
    </div>
  );
}

// AnonEditor makes and runs one check: controls on the left, the result on the right. templateId is null for a
// new check, or the template that is open. A check runs only when asked.
export function AnonEditor({ templateId }: { templateId: number | null }) {
  const [apis, setApis] = useState<Api[] | null>(null);
  const [form, setForm] = useState<AnonForm | null>(null);
  const [tplName, setTplName] = useState("");
  const [loadError, setLoadError] = useState("");
  const [result, setResult] = useState<Result | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [status, setStatus] = useState<{ text: string; href?: string } | null>(null);
  const [asking, setAsking] = useState<"template" | "result" | null>(null);
  const [autorun, setAutorun] = useState(false);
  const handed = useRef(false);

  useEffect(() => {
    let current = true;
    const templates = templateId === null ? Promise.resolve([]) : api.listAnonTemplates();
    Promise.all([api.listApis(), templates]).then(
      ([list, saved]) => {
        if (!current) return;
        setApis(list);
        let hand = null;
        if (!handed.current) {
          handed.current = true;
          hand = takeHandoff();
        }
        if (templateId === null) {
          setForm(hand?.def ? formFromAnonDef(hand.def) : newAnonForm(list));
          return;
        }
        const found = saved.find((t) => t.id === templateId);
        if (!found) {
          setLoadError("No template with this id.");
          return;
        }
        setTplName(found.name);
        setForm(formFromAnonDef(found.definition));
        if (hand?.run) setAutorun(true);
      },
      (err: unknown) => {
        if (current) setLoadError(errorText(err));
      },
    );
    return () => {
      current = false;
    };
  }, [templateId]);

  const def = form === null ? null : buildAnonDef(form);

  // Another API has other fields: start from its own preselection and drop the old result.
  function change(next: AnonForm) {
    if (apis && form && next.api !== form.api) {
      setForm({ ...next, fields: preselectedFields(apis.find((a) => a.slug === next.api)), expect: {} });
      setResult(null);
      setError("");
      setStatus(null);
      return;
    }
    setForm(next);
  }

  async function run() {
    if (!form || !apis || def === null) return;
    const api0 = apis.find((a) => a.slug === form.api);
    const known = new Set(declaredFields(api0).map((f) => f.name));
    const gone = form.fields.filter((n) => !known.has(n));
    setError("");
    setStatus(null);
    if (gone.length > 0) {
      setError(`These fields are not in ${api0?.name ?? form.api}: ${gone.join(", ")}. Uncheck them to run the check.`);
      return;
    }
    setBusy(true);
    try {
      setResult(await api.runAnon(def));
    } catch (err) {
      setError(errorText(err));
    } finally {
      setBusy(false);
    }
  }

  // A template opened with "Run" runs once it is loaded.
  useEffect(() => {
    if (autorun && form) {
      setAutorun(false);
      void run();
    }
  });

  async function saveTemplate(name: string) {
    if (def === null) return;
    setBusy(true);
    setError("");
    try {
      const created = await api.createAnonTemplate(name, def);
      go(`#/anon/templates/${created.id}`);
    } catch (err) {
      setError(errorText(err));
      setBusy(false);
    }
  }

  async function saveChanges() {
    if (def === null || templateId === null) return;
    setBusy(true);
    setError("");
    setStatus(null);
    try {
      await api.updateAnonTemplate(templateId, tplName, def);
      setStatus({ text: "Template saved." });
    } catch (err) {
      setError(errorText(err));
    } finally {
      setBusy(false);
    }
  }

  async function saveResult(name: string) {
    if (!result) return;
    setBusy(true);
    setError("");
    try {
      const saved = await api.saveAnonRun(name, templateId, result.definition);
      notifyNav();
      setAsking(null);
      setStatus({ text: "Results saved.", href: `#/anon/runs/${saved.id}` });
    } catch (err) {
      setError(errorText(err));
    } finally {
      setBusy(false);
    }
  }

  if (loadError) {
    return (
      <>
        <header className="page-head">
          <div>
            <h1>Anonymization check</h1>
          </div>
        </header>
        <ErrorText message={loadError} />
        <p>
          <a className="btn quiet small" href="#/anon">Back to anonymization</a>
        </p>
      </>
    );
  }
  if (apis === null || form === null) return <p className="hint">Loading…</p>;

  return (
    <>
      <header className="page-head">
        <div>
          <h1>{templateId === null ? "New check" : tplName || "Template"}</h1>
          <p className="sub">
            <a className="btn quiet small" href="#/anon">Back to anonymization</a>
          </p>
        </div>
      </header>
      <ErrorText message={error} />
      <div className="editor">
        <section className="panel">
          <AnonControls form={form} apis={apis} onChange={change} />
          <div className="actions">
            <button className="btn" disabled={busy || def === null} onClick={run}>
              {busy ? (
                <>
                  <span className="spinner" aria-hidden="true" /> Running…
                </>
              ) : (
                "Run check"
              )}
            </button>
            <button className="btn quiet" disabled={busy || def === null} onClick={() => setAsking("template")}>
              Save as template
            </button>
            {templateId !== null && (
              <button className="btn quiet" disabled={busy || def === null} onClick={saveChanges}>
                Save changes
              </button>
            )}
            {result && (
              <button className="btn quiet" disabled={busy} onClick={() => setAsking("result")}>
                Save results
              </button>
            )}
            {result && <AnonTagsButton result={result} />}
          </div>
          {asking === "template" && (
            <NamePrompt label="Template name" busy={busy} onSave={saveTemplate} onCancel={() => setAsking(null)} />
          )}
          {asking === "result" && (
            <NamePrompt label="Name for these results" busy={busy} onSave={saveResult} onCancel={() => setAsking(null)} />
          )}
          {status && (
            <p>
              <span className="badge live">{status.text}</span>{" "}
              {status.href && <a className="btn quiet small" href={status.href}>Open</a>}
            </p>
          )}
        </section>
        <div className="preview">
        <AnonGuide />
        {result ? (
          <AnonResult key={result.ranAt + result.total} result={result} saved={false} allowMessages />
        ) : (
          <section className="panel">
            <div className="empty">
              <p>
                <strong>No results yet</strong>
              </p>
              <p className="hint">Choose the fields to check and run the check to see how many messages are anonymized.</p>
            </div>
          </section>
        )}
        </div>
      </div>
    </>
  );
}
