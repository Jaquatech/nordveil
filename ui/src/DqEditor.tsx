import { useEffect, useRef, useState } from "react";
import { api, errorText, type Api, type DqResult as Result } from "./api";
import { NamePrompt } from "./AnonEditor";
import { ErrorText, go, notifyNav } from "./common";
import { DqControls } from "./DqControls";
import { DqGuide } from "./DqGuide";
import { DqResult } from "./DqResult";
import { applyRules, buildDqDef, declaredFields, formFromDqDef, newDqForm, releasedApis, takeHandoff, type DqForm } from "./dqModel";

// DqEditor makes and runs one check: controls on the left, the result on the right. templateId is null for a new
// check, or the template that is open. initialApi is the API a new check starts with. A check runs only when asked.
export function DqEditor({ templateId, initialApi }: { templateId: number | null; initialApi: string | null }) {
  const [apis, setApis] = useState<Api[] | null>(null);
  const [form, setForm] = useState<DqForm | null>(null);
  const [tplName, setTplName] = useState("");
  const [loadError, setLoadError] = useState("");
  const [result, setResult] = useState<Result | null>(null);
  const [busy, setBusy] = useState(false);
  const [suggesting, setSuggesting] = useState(false);
  const [error, setError] = useState("");
  const [status, setStatus] = useState<{ text: string; href?: string } | null>(null);
  const [asking, setAsking] = useState<"template" | "result" | null>(null);
  const [autorun, setAutorun] = useState(false);
  const handed = useRef(false);
  const suggestCount = useRef(0);

  // suggest asks for rules for an API, ticks the fields that got some and fills them in. Only the last ask counts.
  async function suggest(base: DqForm, list: Api[]) {
    const n = ++suggestCount.current;
    setSuggesting(true);
    setError("");
    setStatus(null);
    try {
      const rules = await api.dqSuggest(base.api);
      if (n === suggestCount.current) setForm(applyRules(base, list.find((a) => a.slug === base.api), rules));
    } catch (err) {
      if (n === suggestCount.current) setError(errorText(err));
    } finally {
      if (n === suggestCount.current) setSuggesting(false);
    }
  }

  useEffect(() => {
    let current = true;
    const templates = templateId === null ? Promise.resolve([]) : api.listDqTemplates();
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
          if (hand?.def) {
            setForm(formFromDqDef(hand.def, list.find((a) => a.slug === hand.def!.api)));
            return;
          }
          const released = releasedApis(list);
          const start = released.find((a) => a.slug === initialApi) ?? released[0];
          const base = newDqForm(start?.slug ?? "");
          setForm(base);
          if (start) void suggest(base, list);
          return;
        }
        const found = saved.find((t) => t.id === templateId);
        if (!found) {
          setLoadError("No template with this id.");
          return;
        }
        setTplName(found.name);
        setForm(formFromDqDef(found.definition, list.find((a) => a.slug === found.api)));
        if (hand?.run) setAutorun(true);
      },
      (err: unknown) => {
        if (current) setLoadError(errorText(err));
      },
    );
    return () => {
      current = false;
      suggestCount.current++;
    };
  }, [templateId, initialApi]);

  const api0 = apis && form ? apis.find((a) => a.slug === form.api) : undefined;
  const def = form === null ? null : buildDqDef(form, api0);

  // Another API has other fields: ask for its rules and drop the old result.
  function changeApi(slug: string) {
    if (!apis || !form) return;
    setResult(null);
    void suggest({ ...form, api: slug, fields: [], rules: {} }, apis);
    setForm({ ...form, api: slug, fields: [], rules: {} });
  }

  function suggestAgain() {
    if (!apis || !form) return;
    setResult(null);
    void suggest(form, apis);
  }

  async function run() {
    if (!form || !apis || def === null) return;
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
      setResult(await api.runDq(def));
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
      const created = await api.createDqTemplate(name, def);
      go(`#/dq/templates/${created.id}`);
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
      await api.updateDqTemplate(templateId, tplName, def);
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
      const saved = await api.saveDqRun(name, templateId, result.definition);
      notifyNav();
      setAsking(null);
      setStatus({ text: "Results saved.", href: `#/dq/runs/${saved.id}` });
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
            <h1>Data quality check</h1>
          </div>
        </header>
        <ErrorText message={loadError} />
        <p>
          <a className="btn quiet small" href="#/dq">Back to data quality</a>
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
            <a className="btn quiet small" href="#/dq">Back to data quality</a>
          </p>
        </div>
      </header>
      <ErrorText message={error} />
      <div className="editor">
        <section className="panel">
          <DqControls form={form} apis={apis} onChange={setForm} onApi={changeApi} />
          <div className="actions">
            <button className="btn" disabled={busy || suggesting || def === null} onClick={run}>
              {busy ? (
                <>
                  <span className="spinner" aria-hidden="true" /> Running…
                </>
              ) : (
                "Run check"
              )}
            </button>
            <button className="btn quiet" disabled={busy || suggesting || form.api === ""} onClick={suggestAgain}>
              {suggesting ? "Suggesting…" : "Suggest again"}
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
          <DqGuide />
          {result ? (
            <DqResult key={result.ranAt + result.total} result={result} saved={false} allowMessages />
          ) : (
            <section className="panel">
              <div className="empty">
                <p>
                  <strong>No results yet</strong>
                </p>
                <p className="hint">Tick the fields to check, adjust their rules and run the check.</p>
              </div>
            </section>
          )}
        </div>
      </div>
    </>
  );
}
