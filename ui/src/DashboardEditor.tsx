import { useEffect, useState } from "react";
import {
  api,
  errorText,
  type Api,
  type DashboardDef,
  type DashboardTile,
  type SavedDashboard,
  type SavedReport,
  type TileAccent,
  type TileWidth,
} from "./api";
import { ErrorText, go, notifyNav } from "./common";
import { GroupField } from "./GroupField";
import { knownGroups } from "./groupModel";
import {
  choiceFromRange,
  choiceRange,
  MAX_TILES,
  REFRESH_OPTIONS,
  TILE_ACCENTS,
  TILE_WIDTHS,
  type RangeChoice,
} from "./dashboardModel";
import { RangePicker } from "./RangePicker";

// The dashboard as it is being edited. Nothing is saved until "Save dashboard".
interface Draft {
  name: string;
  group: string;
  description: string;
  refreshSeconds: number;
  range: RangeChoice; // the saved default range; opening the dashboard starts from it
  override: boolean; // apply the range to every report, not only the reports that follow it
  tiles: DashboardTile[];
}

// DashboardEditor sets the name, group, subtitle, refresh interval, default range and tiles of one dashboard.
export function DashboardEditor({ id }: { id: number | null }) {
  const [reports, setReports] = useState<SavedReport[] | null>(null);
  const [dashboards, setDashboards] = useState<SavedDashboard[]>([]);
  const [apis, setApis] = useState<Api[]>([]);
  const [draft, setDraft] = useState<Draft | null>(null);
  const [loadError, setLoadError] = useState("");
  const [addId, setAddId] = useState<number | null>(null);
  const [feedApi, setFeedApi] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [status, setStatus] = useState("");
  const [confirming, setConfirming] = useState(false);

  useEffect(() => {
    let current = true;
    const existing: Promise<SavedDashboard | null> = id === null ? Promise.resolve(null) : api.getDashboard(id);
    Promise.all([api.listReports(), api.listDashboards(), api.listApis(), existing]).then(
      ([list, dashList, apiList, dash]) => {
        if (!current) return;
        setReports(list);
        setDashboards(dashList);
        setApis(apiList.filter((a) => a.releasedFields !== null));
        setAddId(list[0]?.id ?? null);
        setDraft(
          dash === null
            ? { name: "", group: "", description: "", refreshSeconds: 30, range: { kind: "all" }, override: false, tiles: [] }
            : {
                name: dash.name,
                group: dash.definition.group ?? "",
                description: dash.definition.description ?? "",
                refreshSeconds: dash.definition.refreshSeconds,
                range: choiceFromRange(dash.definition.range ?? null),
                override: dash.definition.override ?? false,
                tiles: dash.definition.tiles,
              },
        );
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
      <div className="dash-page">
        <header className="page-head">
          <div>
            <h1>Dashboard</h1>
          </div>
        </header>
        <ErrorText message={loadError} />
        <p>
          <a className="btn quiet small" href="#/dashboards">Back to dashboards</a>
        </p>
      </div>
    );
  }
  if (reports === null || draft === null) return <p className="hint">Loading…</p>;

  const name = draft.name.trim();
  const chosen = reports.find((r) => r.id === addId);
  const full = draft.tiles.length >= MAX_TILES;
  const definition: DashboardDef = {
    ...(draft.group.trim() ? { group: draft.group.trim() } : {}),
    ...(draft.description.trim() ? { description: draft.description.trim() } : {}),
    refreshSeconds: draft.refreshSeconds,
    range: choiceRange(draft.range),
    override: draft.override,
    tiles: draft.tiles,
  };
  const change = (next: (d: Draft) => Draft) => setDraft((d) => (d === null ? d : next(d)));

  function addTile() {
    if (!chosen || full) return;
    const defaultWidth: TileWidth = chosen.definition.chart === "number" ? "quarter" : "half";
    change((d) => ({ ...d, tiles: [...d.tiles, { reportId: chosen.id, width: defaultWidth }] }));
  }

  function addFeedTile() {
    if (full) return;
    const tile: DashboardTile = feedApi
      ? { kind: "feed", api: feedApi, width: "half" }
      : { kind: "feed", width: "half" };
    change((d) => ({ ...d, tiles: [...d.tiles, tile] }));
  }

  function moveTile(i: number, by: number) {
    change((d) => {
      const tiles = [...d.tiles];
      [tiles[i], tiles[i + by]] = [tiles[i + by], tiles[i]];
      return { ...d, tiles };
    });
  }

  function setWidth(i: number, width: TileWidth) {
    change((d) => ({ ...d, tiles: d.tiles.map((t, j) => (j === i ? { ...t, width } : t)) }));
  }

  function setAccent(i: number, accent: string) {
    change((d) => ({
      ...d,
      tiles: d.tiles.map((t, j) => {
        if (j !== i) return t;
        if (!accent) {
          const { accent: _dropped, ...rest } = t;
          return rest;
        }
        return { ...t, accent: accent as TileAccent };
      }),
    }));
  }

  function removeTile(i: number) {
    change((d) => ({ ...d, tiles: d.tiles.filter((_, j) => j !== i) }));
  }

  async function save() {
    if (name === "") return;
    setBusy(true);
    setError("");
    setStatus("");
    try {
      if (id === null) {
        const created = await api.createDashboard(name, definition);
        notifyNav();
        go(`#/dashboards/${created.id}`);
      } else {
        await api.updateDashboard(id, name, definition);
        notifyNav();
        setStatus("Changes saved.");
      }
    } catch (err) {
      setError(errorText(err));
    } finally {
      setBusy(false);
    }
  }

  async function deleteDashboard() {
    if (id === null) return;
    setBusy(true);
    setError("");
    try {
      await api.deleteDashboard(id);
      notifyNav();
      go("#/dashboards");
    } catch (err) {
      setError(errorText(err));
      setBusy(false);
      setConfirming(false);
    }
  }

  return (
    <div className="dash-page">
      <header className="page-head">
        <div>
          <h1>{id === null ? "New dashboard" : name || "Dashboard"}</h1>
        </div>
        {id !== null && (
          <div className="actions">
            <a className="btn quiet" href={`#/dashboards/${id}`}>
              View dashboard
            </a>
          </div>
        )}
      </header>
      <ErrorText message={error} />
      <section className="panel">
        <div className="row">
          <label className="field">
            <span>Dashboard name</span>
            <input value={draft.name} maxLength={100} onChange={(e) => change((d) => ({ ...d, name: e.target.value }))} />
          </label>
          <GroupField
            value={draft.group}
            defaultLabel="Auto (by API or General)"
            groups={knownGroups(reports, dashboards, apis)}
            onChange={(group) => change((d) => ({ ...d, group }))}
          />
          <label className="field">
            <span>Subtitle (optional)</span>
            <input
              value={draft.description}
              maxLength={200}
              placeholder="e.g. Live sales overview and key metrics"
              onChange={(e) => change((d) => ({ ...d, description: e.target.value }))}
            />
          </label>
        </div>

        <label className="field">
          <span>Update every</span>
          <select
            value={draft.refreshSeconds}
            onChange={(e) => change((d) => ({ ...d, refreshSeconds: Number(e.target.value) }))}
          >
            {REFRESH_OPTIONS.map((o) => (
              <option key={o.value} value={o.value}>
                {o.label}
              </option>
            ))}
          </select>
        </label>

        <RangePicker
          choice={draft.range}
          onChoice={(range) => change((d) => ({ ...d, range }))}
          override={draft.override}
          onOverride={(override) => change((d) => ({ ...d, override }))}
        />
        <p className="hint">
          The default date range when the dashboard opens. Reports that follow the dashboard use it; with "Apply to all
          reports" every report does.
        </p>

        <div className="field">
          <span>Tiles</span>
          {draft.tiles.length === 0 && <p className="hint">No tiles yet. Add a saved report below.</p>}
          {draft.tiles.map((t, i) => {
            const isFeed = t.kind === "feed";
            const report = isFeed ? undefined : reports.find((r) => r.id === t.reportId);
            const isNumber = !isFeed && report?.definition.chart === "number";
            const label = isFeed
              ? `Incoming records (${t.api ? (apis.find((a) => a.slug === t.api)?.name ?? t.api) : "All released APIs"})`
              : report
                ? report.name
                : "This report no longer exists";
            return (
              <div className="filter-row" key={`${t.kind ?? "report"}-${t.reportId ?? t.api ?? "all"}-${i}`}>
                <span className="tile-name">{label}</span>
                <select
                  aria-label={`Width of tile ${i + 1}`}
                  value={t.width}
                  onChange={(e) => setWidth(i, e.target.value as TileWidth)}
                >
                  {TILE_WIDTHS.map((w) => (
                    <option key={w.value} value={w.value}>
                      {w.label}
                    </option>
                  ))}
                </select>
                {isNumber && (
                  <select
                    aria-label={`Accent color of tile ${i + 1}`}
                    value={t.accent ?? ""}
                    onChange={(e) => setAccent(i, e.target.value)}
                  >
                    <option value="">Auto accent</option>
                    {TILE_ACCENTS.map((a) => (
                      <option key={a.value} value={a.value}>
                        {a.label}
                      </option>
                    ))}
                  </select>
                )}
                <button className="btn quiet small" disabled={busy || i === 0} onClick={() => moveTile(i, -1)}>
                  Move up
                </button>
                <button
                  className="btn quiet small"
                  disabled={busy || i === draft.tiles.length - 1}
                  onClick={() => moveTile(i, 1)}
                >
                  Move down
                </button>
                <button className="linkbtn" disabled={busy} onClick={() => removeTile(i)}>
                  Remove
                </button>
              </div>
            );
          })}
        </div>

        <div className="row">
          <label className="field">
            <span>Saved report</span>
            <select
              value={addId ?? ""}
              disabled={reports.length === 0}
              onChange={(e) => setAddId(Number(e.target.value))}
            >
              {reports.map((r) => (
                <option key={r.id} value={r.id}>
                  {r.name}
                </option>
              ))}
            </select>
          </label>
          <button className="btn quiet" disabled={busy || !chosen || full} onClick={addTile}>
            Add
          </button>
        </div>
        <div className="row">
          <label className="field">
            <span>Incoming records feed</span>
            <select value={feedApi} onChange={(e) => setFeedApi(e.target.value)}>
              <option value="">All released APIs</option>
              {apis.map((a) => (
                <option key={a.slug} value={a.slug}>
                  {a.name}
                </option>
              ))}
            </select>
          </label>
          <button className="btn quiet" disabled={busy || full} onClick={addFeedTile}>
            Add incoming feed
          </button>
        </div>
        {reports.length === 0 && (
          <p className="hint">
            No saved reports yet. <a href="#/reports/new">Save a report</a> first, then add it here.
          </p>
        )}
        {full && <p className="hint">A dashboard holds at most {MAX_TILES} tiles.</p>}

        <div className="actions">
          <button className="btn" disabled={busy || name === ""} onClick={save}>
            Save dashboard
          </button>
          {status && <span className="badge live">{status}</span>}
          {id !== null && !confirming && (
            <button className="linkbtn" disabled={busy} onClick={() => setConfirming(true)}>
              Delete dashboard
            </button>
          )}
          {id !== null && confirming && (
            <div className="actions">
              <span>Delete this dashboard? Its reports stay.</span>
              <button className="btn small" disabled={busy} onClick={deleteDashboard}>
                Delete
              </button>
              <button className="btn quiet small" disabled={busy} onClick={() => setConfirming(false)}>
                Cancel
              </button>
            </div>
          )}
        </div>
      </section>
    </div>
  );
}
