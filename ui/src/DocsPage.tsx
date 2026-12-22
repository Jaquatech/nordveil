import { useEffect, useMemo, useState } from "react";
import { api, errorText, type DocDetail, type DocSummary, type SystemInfo } from "./api";
import { parseChangelog } from "./changelogModel";
import { ErrorText, go } from "./common";
import { Markdown } from "./Markdown";

export type DocsTab = "docs" | "history" | "system";

function formatBytes(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes <= 0) return "—";
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  if (bytes < 1024 * 1024 * 1024) return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
  return `${(bytes / (1024 * 1024 * 1024)).toFixed(2)} GB`;
}

function showVal(v: string | undefined): string {
  if (!v || v === "unknown") return "—";
  return v;
}

function KV({ label, value }: { label: string; value: string }) {
  const missing = value === "" || value === "—" || value === "unknown";
  return (
    <div className="kv-row">
      <dt>{label}</dt>
      <dd className={missing ? "mono muted" : "mono"} title={missing ? undefined : value}>
        {missing ? "—" : value}
      </dd>
    </div>
  );
}

function DocumentationTab({ docName }: { docName: string }) {
  const [docs, setDocs] = useState<DocSummary[] | null>(null);
  const [doc, setDoc] = useState<DocDetail | null>(null);
  const [listError, setListError] = useState("");
  const [docError, setDocError] = useState("");

  useEffect(() => {
    let active = true;
    api.listDocs().then(
      (list) => {
        if (active) setDocs(list);
      },
      (err: unknown) => {
        if (active) setListError(errorText(err));
      },
    );
    return () => {
      active = false;
    };
  }, []);

  useEffect(() => {
    let active = true;
    setDoc(null);
    setDocError("");
    api.getDoc(docName).then(
      (d) => {
        if (active) setDoc(d);
      },
      (err: unknown) => {
        if (active) setDocError(errorText(err));
      },
    );
    return () => {
      active = false;
    };
  }, [docName]);

  const docNames = useMemo(() => (docs ?? []).map((d) => d.name), [docs]);

  return (
    <div className="docs-layout">
      <nav className="docs-nav panel" aria-label="Documents">
        <ErrorText message={listError} />
        {docs === null && !listError && <p className="hint">Loading…</p>}
        <ul>
          {(docs ?? []).map((d) => {
            const active = d.name === docName;
            return (
              <li key={d.name}>
                <a
                  href={d.name === "readme" ? "#/docs" : `#/docs/${d.name}`}
                  className={active ? "on" : undefined}
                  aria-current={active ? "page" : undefined}
                  title={d.title}
                >
                  {d.title}
                </a>
              </li>
            );
          })}
        </ul>
      </nav>

      <section className="panel docs-article">
        <ErrorText message={docError} />
        {doc === null && !docError && <p className="hint">Loading document…</p>}
        {doc && <Markdown docNames={docNames}>{doc.markdown}</Markdown>}
      </section>
    </div>
  );
}

function HistoryTab() {
  const [markdown, setMarkdown] = useState<string | null>(null);
  const [runningVersion, setRunningVersion] = useState<string | undefined>(undefined);
  const [error, setError] = useState("");

  useEffect(() => {
    let active = true;
    Promise.all([api.getChangelog(), api.getSystem().catch(() => null)]).then(
      ([cl, sys]) => {
        if (!active) return;
        setMarkdown(cl.markdown);
        setRunningVersion(sys?.core.version);
      },
      (err: unknown) => {
        if (active) setError(errorText(err));
      },
    );
    return () => {
      active = false;
    };
  }, []);

  if (error) return <ErrorText message={error} />;
  if (markdown === null) return <p className="hint">Loading changelog…</p>;

  const releases = parseChangelog(markdown);
  return (
    <div className="release-list">
      {releases.length === 0 ? (
        <section className="panel">
          <Markdown>{markdown}</Markdown>
        </section>
      ) : (
        releases.map((rel) => {
          const isRunning = runningVersion !== undefined && runningVersion !== "unknown" && rel.version === runningVersion;
          return (
            <article key={rel.version} className="panel release-block">
              <header className="release-head">
                <h2>
                  {rel.version}{" "}
                  {isRunning && <span className="badge live">running</span>}
                </h2>
                {rel.date && <p className="hint">{rel.date}</p>}
              </header>
              {rel.sections.map((sec, idx) => (
                <div key={`${sec.title ?? ""}-${idx}`} className="release-section">
                  {sec.title && <h3>{sec.title}</h3>}
                  <Markdown>{sec.body}</Markdown>
                </div>
              ))}
            </article>
          );
        })
      )}
    </div>
  );
}

function PackagesPanel({ info }: { info: SystemInfo }) {
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState("");
  const needle = query.trim().toLowerCase();
  const filteredNpm = useMemo(
    () =>
      needle === ""
        ? info.packages.npm
        : info.packages.npm.filter(
            (p) => p.name.toLowerCase().includes(needle) || p.license.toLowerCase().includes(needle),
          ),
    [info.packages.npm, needle],
  );

  return (
    <section className="panel">
      <div className="panel-head">
        <h2>Third-party packages</h2>
        <button className="btn quiet small" aria-expanded={open} onClick={() => setOpen((v) => !v)}>
          {open ? "Hide packages" : `Show all ${info.packages.npm.length} npm + ${info.packages.go.length} Go packages`}
        </button>
      </div>
      {info.packages.summary.length > 0 && (
        <div className="chip-row" aria-label="Licence summary">
          {info.packages.summary.map((s) => (
            <span key={s.license} className="badge draft">
              {s.license} · {s.count}
            </span>
          ))}
        </div>
      )}
      {open && (
        <div className="stack">
          <div className="stack">
            <div className="panel-head">
              <h3>npm packages ({filteredNpm.length})</h3>
              <input
                type="search"
                aria-label="Search npm packages"
                placeholder="Search by name or licence"
                value={query}
                onChange={(e) => setQuery(e.target.value)}
                className="pkg-search"
              />
            </div>
            <div className="scroll">
              <table>
                <thead>
                  <tr>
                    <th>Name</th>
                    <th>Version</th>
                    <th>Licence</th>
                    <th>Scope</th>
                  </tr>
                </thead>
                <tbody>
                  {filteredNpm.map((p) => (
                    <tr key={`${p.name}@${p.version}`}>
                      <td className="mono">{p.name}</td>
                      <td className="mono">{p.version}</td>
                      <td>{p.license}</td>
                      <td>{p.scope}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </div>

          <div className="stack">
            <h3>Go modules ({info.packages.go.length})</h3>
            <div className="scroll">
              <table>
                <thead>
                  <tr>
                    <th>Module</th>
                    <th>Version</th>
                    <th>Kind</th>
                  </tr>
                </thead>
                <tbody>
                  {info.packages.go.map((m) => (
                    <tr key={`${m.name}@${m.version}`}>
                      <td className="mono">{m.name}</td>
                      <td className="mono">{m.version}</td>
                      <td>{m.indirect ? "indirect" : "direct"}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </div>
        </div>
      )}
    </section>
  );
}

function SystemTab() {
  const [info, setInfo] = useState<SystemInfo | null>(null);
  const [error, setError] = useState("");

  useEffect(() => {
    let active = true;
    api.getSystem().then(
      (s) => {
        if (active) setInfo(s);
      },
      (err: unknown) => {
        if (active) setError(errorText(err));
      },
    );
    return () => {
      active = false;
    };
  }, []);

  if (error) return <ErrorText message={error} />;
  if (info === null) return <p className="hint">Loading system information…</p>;

  const { core, ui, agent, runtime } = info;
  const mismatch =
    agent.reachable &&
    ((agent.version && agent.version !== core.version) ||
      (agent.commit && agent.commit !== "unknown" && core.commit !== "unknown" && agent.commit !== core.commit));

  return (
    <div className="stack">
      <div className="sys-grid">
        <section className="panel">
          <div className="panel-head">
            <h2>Core &amp; Web UI</h2>
            <span className="badge live">running</span>
          </div>
          <dl className="kv-list">
            <KV label="Core version" value={showVal(core.version)} />
            <KV label="UI version" value={showVal(ui.version)} />
            <KV label="Commit" value={showVal(core.commit)} />
            <KV label="Built" value={showVal(core.built)} />
            <KV label="Go runtime" value={showVal(core.goVersion)} />
          </dl>
        </section>

        <section className="panel">
          <div className="panel-head">
            <h2>Ingest Agent</h2>
            <span className={agent.reachable ? "badge live" : "badge fail"}>
              {agent.reachable ? "Reachable" : "Unreachable"}
            </span>
          </div>
          {agent.reachable ? (
            <dl className="kv-list">
              <KV label="Version" value={showVal(agent.version)} />
              <KV label="Commit" value={showVal(agent.commit)} />
              <KV label="Built" value={showVal(agent.built)} />
              <KV label="Go runtime" value={showVal(agent.goVersion)} />
              <KV
                label="Released APIs loaded"
                value={agent.releasedApis !== undefined ? String(agent.releasedApis) : "—"}
              />
            </dl>
          ) : (
            <p className="hint">{agent.error || "Agent did not respond."}</p>
          )}
        </section>
      </div>

      {mismatch && (
        <p className="warning" role="note">
          Core ({core.version} / {core.commit}) and Agent ({agent.version} / {agent.commit}) report different builds.
          Rebuild both from the same commit.
        </p>
      )}

      <section className="panel">
        <h2>Listeners, databases and storage</h2>
        <div className="kv-grid">
          <dl className="kv-list">
            <KV label="Core listener" value={runtime.coreListen} />
            <KV label="Ingest agent host" value={showVal(runtime.agentHost)} />
            <KV label="ClickHouse host" value={showVal(runtime.clickhouseHost)} />
            <KV label="Secure cookies" value={runtime.cookieSecure ? "Enabled" : "Disabled (local HTTP)"} />
            <KV label="HysHys catalogue" value={showVal(runtime.hyshysCatalogue)} />
          </dl>
          <dl className="kv-list">
            <KV
              label="PostgreSQL"
              value={runtime.postgresVersion ? `v${runtime.postgresVersion} · ${formatBytes(runtime.postgresBytes)}` : "—"}
            />
            <KV
              label="ClickHouse"
              value={
                runtime.clickhouseVersion
                  ? `v${runtime.clickhouseVersion} · ${formatBytes(runtime.clickhouseBytes)}`
                  : "—"
              }
            />
            <KV
              label="Stored records"
              value={runtime.clickhouseRecords ? runtime.clickhouseRecords.toLocaleString() : "0"}
            />
            {runtime.counts && (
              <>
                <KV
                  label="APIs (released)"
                  value={`${runtime.counts.apis} (${runtime.counts.releasedApis})`}
                />
                <KV
                  label="Reports / Dashboards"
                  value={`${runtime.counts.reports} / ${runtime.counts.dashboards}`}
                />
                <KV
                  label="Users"
                  value={String(runtime.counts.users)}
                />
                <KV
                  label="Anon checks (tpl / saved)"
                  value={`${runtime.counts.anonTemplates} / ${runtime.counts.anonRuns}`}
                />
                <KV
                  label="DQ checks (tpl / saved)"
                  value={`${runtime.counts.dqTemplates} / ${runtime.counts.dqRuns}`}
                />
              </>
            )}
          </dl>
        </div>
      </section>

      <PackagesPanel info={info} />
    </div>
  );
}

// DocsPage provides embedded documentation, version history (CHANGELOG.md), and live system information.
export function DocsPage({ doc, tab }: { doc: string; tab: DocsTab }) {
  function setTab(next: DocsTab) {
    if (next === "docs") go(doc === "readme" ? "#/docs" : `#/docs/${doc}`);
    else go(`#/docs?tab=${next}`);
  }

  return (
    <>
      <header className="page-head">
        <div>
          <h1>Docs</h1>
          <p className="sub">Documentation, release history, and how this installation is set up.</p>
        </div>
      </header>
      <div className="dash-tabs" role="tablist" aria-label="Docs sections">
        {(
          [
            { key: "docs", label: "Documentation" },
            { key: "history", label: "Version history" },
            { key: "system", label: "System information" },
          ] as const
        ).map((t) => (
          <button
            key={t.key}
            type="button"
            role="tab"
            aria-selected={tab === t.key}
            className={tab === t.key ? "dash-tab on" : "dash-tab"}
            onClick={() => setTab(t.key)}
          >
            {t.label}
          </button>
        ))}
      </div>
      {tab === "docs" && <DocumentationTab docName={doc} />}
      {tab === "history" && <HistoryTab />}
      {tab === "system" && <SystemTab />}
    </>
  );
}
