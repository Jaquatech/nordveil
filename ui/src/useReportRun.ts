import { useEffect, useRef, useState } from "react";
import { errorText, type ReportResult } from "./api";

const DEBOUNCE_MS = 400;

export type LoadReport = (signal: AbortSignal) => Promise<ReportResult>;

// useReportRun runs a report. query is the key: a change of it runs again, 400 ms later. It is null while there is
// nothing to run (the form is incomplete). load runs the report; null means nothing to run either. With everyMs > 0
// it runs again that long after each run ends, so runs never overlap. While the page is hidden it does not run
// again; when it is shown again it runs at once. Each run before is aborted. The last result stays while a new one loads.
export function useReportRun(query: string | null, everyMs: number, load: LoadReport | null) {
  const [result, setResult] = useState<ReportResult | null>(null);
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);
  const [updatedAt, setUpdatedAt] = useState<Date | null>(null);
  const loadRef = useRef(load);
  const runnable = query !== null && load !== null;

  // Runs after each render and before the run effect below, so a run uses the load of its own render.
  useEffect(() => {
    loadRef.current = load;
  });

  useEffect(() => {
    if (!runnable) {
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
      const load = loadRef.current;
      if (load === null) return;
      busy = true;
      controller = new AbortController();
      setLoading(true);
      try {
        const next = await load(controller.signal);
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
  }, [query, everyMs, runnable]);

  return { result, error, loading, updatedAt };
}
