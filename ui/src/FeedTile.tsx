import { useEffect, useState } from "react";
import { api, errorText, type Api, type DashboardRange, type FeedField, type FeedResult, type TileWidth } from "./api";
import { ErrorText } from "./common";
import { rangeText } from "./dashboardModel";
import { formatClock, formatNumberText, formatReceived } from "./format";
import { isAdmin, useSession } from "./session";

const FEED_LIMIT = 8;

function tileClass(width: TileWidth): string {
  return width === "full" ? "panel tile w-full full" : `panel tile w-${width}`;
}

function formatSummaryField(field: FeedField, apiDef: Api | undefined): string {
  const def = apiDef?.releasedFields?.find((f) => f.name === field.name);
  if (def?.type === "decimal") {
    return formatNumberText(field.value, def.decimals ?? 2, 6);
  }
  if (def && (def.type === "integer" || def.type === "number")) {
    return formatNumberText(field.value, null, 6);
  }
  return field.value;
}

// FeedTile shows the latest incoming records safely: reportable summary values (omitted for viewers) and
// <TAG_N> anonymization placeholders only. Unmasked personal data is never returned by core.
export function FeedTile({
  apiSlug,
  apis,
  width,
  range,
  override,
  everyMs,
  reloadTick,
  onUpdated,
}: {
  apiSlug?: string;
  apis: Api[];
  width: TileWidth;
  range: DashboardRange | null;
  override: boolean;
  everyMs: number;
  reloadTick: number;
  onUpdated: (at: Date) => void;
}) {
  const admin = isAdmin(useSession().role);
  const tz = Intl.DateTimeFormat().resolvedOptions().timeZone;
  const activeRange = override ? range : null;
  const rangeKey = JSON.stringify(activeRange);

  const [result, setResult] = useState<FeedResult | null>(null);
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);

  useEffect(() => {
    let stopped = false;
    let timer = 0;
    const controller = new AbortController();

    const load = async () => {
      if (document.hidden && result !== null) {
        if (everyMs > 0) timer = window.setTimeout(load, everyMs);
        return;
      }
      setLoading(true);
      try {
        const res = await api.dashboardFeed(
          { api: apiSlug || undefined, tz, range: activeRange, limit: FEED_LIMIT },
          controller.signal,
        );
        if (!stopped) {
          setResult(res);
          setError("");
          onUpdated(new Date());
        }
      } catch (err) {
        if (!stopped && !controller.signal.aborted) {
          setError(errorText(err));
        }
      } finally {
        if (!stopped) {
          setLoading(false);
          if (everyMs > 0) timer = window.setTimeout(load, everyMs);
        }
      }
    };

    void load();
    return () => {
      stopped = true;
      controller.abort();
      window.clearTimeout(timer);
    };
  }, [apiSlug, tz, rangeKey, everyMs, reloadTick, onUpdated]);

  const apiLabel = apiSlug ? (apis.find((a) => a.slug === apiSlug)?.name ?? apiSlug) : "All released APIs";

  return (
    <section className={tileClass(width)}>
      <div className="panel-head">
        <div>
          <h2>Incoming records</h2>
          <p className="hint tile-range">
            {apiLabel}
            {override ? ` · Dashboard range: ${rangeText(range)}` : ""}
          </p>
        </div>
        {everyMs > 0 && <span className="badge live">Live</span>}
      </div>
      <ErrorText message={error} />
      {result === null && !error && <p className="hint">Loading…</p>}
      {result && result.items.length === 0 && <p className="hint">No incoming records yet.</p>}
      {result && result.items.length > 0 && (
        <ul className={loading ? "feed-list reloading" : "feed-list"} aria-busy={loading}>
          {result.items.map((item, i) => {
            const apiDef = apis.find((a) => a.slug === item.api);
            const summaryText =
              item.summary.length > 0
                ? item.summary.map((f) => formatSummaryField(f, apiDef)).join(" · ")
                : formatReceived(item.receivedAt);
            const received = new Date(item.receivedAt);
            const clock = Number.isNaN(received.getTime()) ? "" : formatClock(received);
            return (
              <li className="feed-row" key={`${item.api}-${item.receivedAt}-${i}`}>
                {!apiSlug && (
                  <span className="feed-api">
                    {admin ? <a href={`#/apis/${encodeURIComponent(item.api)}`}>{item.apiName}</a> : item.apiName}
                  </span>
                )}
                <span className="feed-summary" title={summaryText}>
                  {summaryText}
                </span>
                <span className="feed-tags">
                  {item.tags.map((tok) => (
                    <code className="feed-tag" key={tok}>
                      {tok}
                    </code>
                  ))}
                </span>
                {clock && (
                  <span className="feed-time hint" title={formatReceived(item.receivedAt)}>
                    {clock}
                  </span>
                )}
              </li>
            );
          })}
        </ul>
      )}
    </section>
  );
}
