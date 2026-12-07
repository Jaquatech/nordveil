import { useEffect, useState } from "react";
import {
  api,
  errorText,
  type DashboardDef,
  type DashboardTile,
  type SavedDashboard,
  type SavedReport,
  type TileWidth,
} from "./api";
import { ErrorText, go } from "./common";
import {
  choiceFromRange,
  choiceRange,
  MAX_TILES,
  REFRESH_OPTIONS,
  type RangeChoice,
} from "./dashboardModel";
import { RangePicker } from "./RangePicker";

// The dashboard as it is being edited. Nothing is saved until "Save dashboard".
interface Draft {
  name: string;
  refreshSeconds: number;
  range: RangeChoice; // the saved default range; opening the dashboard starts from it
  override: boolean; // apply the range to every report, not only the reports that follow it
  tiles: DashboardTile[];
}

// DashboardEditor sets the name, the refresh interval and the tiles of one dashboard. id is null for a new one.
export function DashboardEditor({ id }: { id: number | null }) {
  const [reports, setReports] = useState<SavedReport[] | null>(null);
  const [draft, setDraft] = useState<Draft | null>(null);
  const [loadError, setLoadError] = useState("");
  const [addId, setAddId] = useState<number | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [status, setStatus] = useState("");
  const [confirming, setConfirming] = useState(false);

  useEffect(() => {
    let current = true;
    const existing: Promise<SavedDashboard | null> = id === null ? Promise.resolve(null) : api.getDashboard(id);
    Promise.all([api.listReports(), existing]).then(
      ([list, dash]) => {
        if (!current) return;
        setReports(list);
        setAddId(list[0]?.id ?? null);
        setDraft(
          dash === null
            ? { name: "", refreshSeconds: 30, range: { kind: "all" }, override: false, tiles: [] }
            : {
                name: dash.name,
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
      <>
        <header className="page-head">
          <div>
            <h1>Dashboard</h1>
          </div>
        </header>
        <ErrorText message={loadError} />
        <p>
          <a className="btn quiet small" href="#/dashboards">Back to dashboards</a>
        </p>
      </>
    );
  }
  if (reports === null || draft === null) return <p className="hint">Loading…</p>;

  const name = draft.name.trim();
  const chosen = reports.find((r) => r.id === addId);
  const full = draft.tiles.length >= MAX_TILES;
  const definition: DashboardDef = {
    refreshSeconds: draft.refreshSeconds,
    range: choiceRange(draft.range),
    override: draft.override,
    tiles: draft.tiles,
  };
  const change = (next: (d: Draft) => Draft) => setDraft((d) => (d === null ? d : next(d)));

  function addTile() {
    if (!chosen || full) return;
    change((d) => ({ ...d, tiles: [...d.tiles, { reportId: chosen.id, width: "half" }] }));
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
        go(`#/dashboards/${created.id}`);
      } else {
        await api.updateDashboard(id, name, definition);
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
      go("#/dashboards");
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
          <h1>{id === null ? "New dashboard" : name || "Dashboard"}</h1>
        </div>
      </header>
      <ErrorText message={error} />
      <section className="panel">
        <label className="field">
          <span>Dashboard name</span>
          <input value={draft.name} maxLength={100} onChange={(e) => change((d) => ({ ...d, name: e.target.value }))} />
        </label>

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
            const report = reports.find((r) => r.id === t.reportId);
            return (
              <div className="filter-row" key={`${t.reportId}-${i}`}>
                <span className="tile-name">{report ? report.name : "This report no longer exists"}</span>
                <select
                  aria-label={`Width of tile ${i + 1}`}
                  value={t.width}
                  onChange={(e) => setWidth(i, e.target.value as TileWidth)}
                >
                  <option value="half">Half width</option>
                  <option value="full">Full width</option>
                </select>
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
    </>
  );
}
