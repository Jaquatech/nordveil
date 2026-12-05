import { useEffect, useState } from "react";
import { api, errorText, type ReportResult } from "./api";

const DEBOUNCE_MS = 400;

// useReportRun runs a report definition (given as JSON text, or null while the form is incomplete).
// It runs 400 ms after the definition changes, aborts the run before, and with everyMs > 0 runs again that long
// after each run ends, so runs never overlap. The last result stays while a new one loads.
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
    let timer = 0;
    let controller: AbortController | null = null;
    const run = async () => {
      controller = new AbortController();
      setLoading(true);
      try {
        const next = await api.runReport(JSON.parse(query), controller.signal);
        if (!stopped) {
          setResult(next);
          setError("");
          setUpdatedAt(new Date());
        }
      } catch (err) {
        if (!stopped) setError(errorText(err));
      } finally {
        if (!stopped) {
          setLoading(false);
          if (everyMs > 0) timer = window.setTimeout(run, everyMs);
        }
      }
    };
    timer = window.setTimeout(run, DEBOUNCE_MS);
    return () => {
      stopped = true;
      window.clearTimeout(timer);
      controller?.abort();
    };
  }, [query, everyMs]);

  return { result, error, loading, updatedAt };
}
