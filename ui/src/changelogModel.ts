// Parses Keep-a-Changelog markdown into structured releases for the Version history tab.

export interface ChangelogSection {
  title: string | null;
  body: string;
}

export interface ChangelogRelease {
  version: string;
  date: string | null;
  unreleased: boolean;
  sections: ChangelogSection[];
}

const RELEASE = /^##\s+\[([^\]]+)\](?:\s+-\s+(.+?))?\s*$/;
const SECTION = /^###\s+(.+?)\s*$/;

export function parseChangelog(markdown: string): ChangelogRelease[] {
  const releases: ChangelogRelease[] = [];
  let release: ChangelogRelease | null = null;
  let title: string | null = null;
  let lines: string[] = [];

  const flush = () => {
    if (release === null) return;
    const body = lines.join("\n").trim();
    if (title !== null || body !== "") release.sections.push({ title, body });
    title = null;
    lines = [];
  };

  for (const rawLine of markdown.split(/\r?\n/)) {
    const rm = RELEASE.exec(rawLine);
    if (rm) {
      flush();
      const ver = rm[1].trim();
      const unreleased = ver.toLowerCase() === "unreleased";
      release = {
        version: unreleased ? "Unreleased" : ver,
        date: unreleased ? null : (rm[2]?.trim() || null),
        unreleased,
        sections: [],
      };
      releases.push(release);
      continue;
    }
    if (release === null) continue;
    const sm = SECTION.exec(rawLine);
    if (sm) {
      flush();
      title = sm[1].trim();
      continue;
    }
    lines.push(rawLine);
  }
  flush();
  return releases;
}
