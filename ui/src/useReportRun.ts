import { useEffect, useState } from "react";
import { api, errorText, type ReportDef, type ReportResult } from "./api";

const DEBOUNCE_MS = 400;

// useReportRun runs a report definition (given as JSON text, or null while the form is incomplete).
// It runs 400 ms after the definition changes, aborts the run before, and with everyMs > 0 runs again that long
// after each run ends, so runs never overlap. While the page is hidden it does not run again; when it is shown
// again it runs at once. The last result stays while a new one loads.
export function useReportRun(query: string | null, everyMs: number) {
  const [result, setResult] = useState<ReportResult | null>(null);
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);
  const [updatedAt, setUpdatedAt] = useState<Date | null>(null);

  useEffect(() => {
    if (query === null) {
      setLoading(false);
      return;
    }
    let stopped = false;
    let busy = false;
    let timer = 0;
    let controller: AbortController | null = null;

    const schedule = () => {
      if (everyMs > 0 && !document.hidden) timer = window.setTimeout(run, everyMs);
    };
    const run = async () => {
      window.clearTimeout(timer);
      busy = true;
      controller = new AbortController();
      setLoading(true);
      try {
        const next = await api.runReport(JSON.parse(query) as ReportDef, controller.signal);
        if (!stopped) {
          setResult(next);
          setError("");
          setUpdatedAt(new Date());
        }
      } catch (err) {
        if (!stopped) setError(errorText(err));
      } finally {
        busy = false;
        if (!stopped) {
          setLoading(false);
          schedule();
        }
      }
    };
    const onVisible = () => {
      if (everyMs > 0 && !document.hidden && !busy) run();
    };

    timer = window.setTimeout(run, DEBOUNCE_MS);
    if (everyMs > 0) document.addEventListener("visibilitychange", onVisible);
    return () => {
      stopped = true;
      window.clearTimeout(timer);
      controller?.abort();
      document.removeEventListener("visibilitychange", onVisible);
    };
  }, [query, everyMs]);

  return { result, error, loading, updatedAt };
}
