import { useEffect, useState } from "react";
import { api, errorText, type AnonSaved as Saved } from "./api";
import { AnonResult } from "./AnonResult";
import { AnonTagsButton } from "./AnonTagsButton";
import { describeDef, setHandoff } from "./anonModel";
import { ErrorText, go, notifyNav } from "./common";
import { formatReceived } from "./format";
import { isAdmin, useSession } from "./session";

// AnonSaved shows one saved result: its counts as they were saved, and the check that made them.
// On the user side it is strictly read only (no raw message inspection, no run again or delete).
export function AnonSaved({ id, userSide = false }: { id: number; userSide?: boolean }) {
  const admin = isAdmin(useSession().role);
  const backHref = userSide ? "#/anon-reports" : "#/anon";
  const backLabel = userSide ? "Back to anonymization reports" : "Back to anonymization";
  const [saved, setSaved] = useState<Saved | null>(null);
  const [error, setError] = useState("");
  const [confirming, setConfirming] = useState(false);

  useEffect(() => {
    let current = true;
    api.getAnonRun(id).then(
      (s) => {
        if (current) setSaved(s);
      },
      (err: unknown) => {
        if (current) setError(errorText(err));
      },
    );
    return () => {
      current = false;
    };
  }, [id]);

  // Run again opens the template when the result came from one (its range may be relative), else the saved
  // definition with its absolute range.
  async function runAgain() {
    if (!saved) return;
    setError("");
    try {
      if (saved.templateId !== null) {
        const templates = await api.listAnonTemplates();
        if (templates.some((t) => t.id === saved.templateId)) {
          go(`#/anon/templates/${saved.templateId}`);
          return;
        }
      }
      setHandoff({ def: saved.definition });
      go("#/anon/new");
    } catch (err) {
      setError(errorText(err));
    }
  }

  async function remove() {
    try {
      await api.deleteAnonRun(id);
      notifyNav();
      go("#/anon");
    } catch (err) {
      setError(errorText(err));
      setConfirming(false);
    }
  }

  if (!saved) {
    return (
      <>
        <ErrorText message={error} />
        {error ? (
          <p>
            <a className="btn quiet small" href={backHref}>{backLabel}</a>
          </p>
        ) : (
          <p className="hint">Loading…</p>
        )}
      </>
    );
  }

  return (
    <>
      <header className="page-head">
        <div>
          <h1>{saved.name}</h1>
          <p className="sub">
            {saved.api} · saved {formatReceived(saved.createdAt)} · <a className="btn quiet small" href={backHref}>{backLabel}</a>
          </p>
        </div>
        <div className="actions">
          {!userSide && (
            <button className="btn" onClick={() => void runAgain()}>
              Run again
            </button>
          )}
          <AnonTagsButton result={saved.result} />
          {userSide && admin && (
            <a className="btn quiet small" href={`#/anon/runs/${id}`}>
              Open in Administration
            </a>
          )}
          {!userSide &&
            (!confirming ? (
              <button className="btn danger" onClick={() => setConfirming(true)}>
                Delete report
              </button>
            ) : (
              <span className="actions">
                <span>Delete this report?</span>
                <button className="btn danger small" onClick={() => void remove()}>
                  Yes, delete
                </button>
                <button className="btn quiet small" onClick={() => setConfirming(false)}>
                  Cancel
                </button>
              </span>
            ))}
        </div>
      </header>
      <ErrorText message={error} />
      <p>Checked {describeDef(saved.definition)}.</p>
      <AnonResult result={saved.result} saved allowMessages={!userSide && admin} />
    </>
  );
}
