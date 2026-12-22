import { useEffect, useState } from "react";
import {
  api,
  type AnonRunSummary,
  type Api,
  type DqRunSummary,
  type SavedDashboard,
  type SavedReport,
} from "./api";
import { NAV_EVENT } from "./common";
import { apiDisplayName, effectiveDashboardGroup, effectiveReportGroup, groupByLabel } from "./groupModel";
import { canBuild, useSession } from "./session";

interface NavItem {
  id: number;
  name: string;
  href: string;
}

interface TreeSectionProps {
  title: string;
  href: string;
  active: boolean;
  newHref?: string;
  newLabel?: string;
  groups: { group: string; items: NavItem[] }[];
  activeHref: string;
  emptyText: string;
}

function TreeSection({ title, href, active, newHref, newLabel, groups, activeHref, emptyText }: TreeSectionProps) {
  return (
    <div className="tree-section">
      <div className="tree-section-head">
        <a href={href} className={active ? "tree-section-title on" : "tree-section-title"}>
          {title}
        </a>
        {newHref && (
          <a href={newHref} className="tree-add" title={newLabel} aria-label={newLabel}>
            +
          </a>
        )}
      </div>
      {groups.length === 0 ? (
        <p className="tree-empty">{emptyText}</p>
      ) : (
        groups.map((g) => (
          <details key={g.group} className="tree-group" open>
            <summary>{g.group}</summary>
            <div className="tree-items">
              {g.items.map((item) => {
                const isCurrent = activeHref === item.href;
                return (
                  <a
                    key={item.id}
                    href={item.href}
                    className={isCurrent ? "on" : undefined}
                    aria-current={isCurrent ? "page" : undefined}
                    title={item.name}
                  >
                    {item.name}
                  </a>
                );
              })}
            </div>
          </details>
        ))
      )}
    </div>
  );
}

// UserSidebar renders the user-side reporting navigation: Dashboards, Reports, Anonymization and Data quality
// organized into collapsible groups.
export function UserSidebar({ activeHref, section }: { activeHref: string; section: string }) {
  const build = canBuild(useSession().role);
  const [dashboards, setDashboards] = useState<SavedDashboard[]>([]);
  const [reports, setReports] = useState<SavedReport[]>([]);
  const [apis, setApis] = useState<Api[]>([]);
  const [anonRuns, setAnonRuns] = useState<AnonRunSummary[]>([]);
  const [dqRuns, setDqRuns] = useState<DqRunSummary[]>([]);

  useEffect(() => {
    let active = true;
    function load() {
      Promise.all([
        api.listDashboards(),
        api.listReports(),
        api.listApis(),
        api.listAnonRuns().catch(() => [] as AnonRunSummary[]),
        api.listDqRuns().catch(() => [] as DqRunSummary[]),
      ]).then(
        ([d, r, a, an, dq]) => {
          if (!active) return;
          setDashboards(d);
          setReports(r);
          setApis(a);
          setAnonRuns(an);
          setDqRuns(dq);
        },
        () => {
          // Sidebar stays usable even if a background refresh fails.
        },
      );
    }
    load();
    window.addEventListener(NAV_EVENT, load);
    return () => {
      active = false;
      window.removeEventListener(NAV_EVENT, load);
    };
  }, []);

  const dashboardGroups = groupByLabel(
    dashboards.map((d) => ({ id: d.id, name: d.name, href: `#/dashboards/${d.id}`, raw: d })),
    (item) => effectiveDashboardGroup(item.raw, reports, apis),
  );
  const reportGroups = groupByLabel(
    reports.map((r) => ({ id: r.id, name: r.name, href: `#/reports/${r.id}`, raw: r })),
    (item) => effectiveReportGroup(item.raw, apis),
  );
  const anonGroups = groupByLabel(
    anonRuns.map((r) => ({ id: r.id, name: r.name, href: `#/anon-reports/${r.id}`, api: r.api })),
    (item) => apiDisplayName(item.api, apis),
  );
  const dqGroups = groupByLabel(
    dqRuns.map((r) => ({ id: r.id, name: r.name, href: `#/dq-reports/${r.id}`, api: r.api })),
    (item) => apiDisplayName(item.api, apis),
  );

  return (
    <nav className="tree-nav" aria-label="Reporting navigation">
      <TreeSection
        title="Dashboards"
        href="#/dashboards"
        active={section === "dashboards" && activeHref === "#/dashboards"}
        newHref={build ? "#/dashboards/new" : undefined}
        newLabel="New dashboard"
        groups={dashboardGroups}
        activeHref={activeHref}
        emptyText="No dashboards yet"
      />
      <TreeSection
        title="Reports"
        href="#/reports"
        active={section === "reports" && activeHref === "#/reports"}
        newHref={build ? "#/reports/new" : undefined}
        newLabel="New report"
        groups={reportGroups}
        activeHref={activeHref}
        emptyText="No reports yet"
      />
      <TreeSection
        title="Anonymization"
        href="#/anon-reports"
        active={section === "anon-reports" && activeHref === "#/anon-reports"}
        groups={anonGroups}
        activeHref={activeHref}
        emptyText="No saved checks"
      />
      <TreeSection
        title="Data quality"
        href="#/dq-reports"
        active={section === "dq-reports" && activeHref === "#/dq-reports"}
        groups={dqGroups}
        activeHref={activeHref}
        emptyText="No saved checks"
      />
    </nav>
  );
}
