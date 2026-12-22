import { Fragment, type ReactNode } from "react";

// Pure zero-dependency React Markdown renderer (no dangerouslySetInnerHTML).
// Supports headings, paragraphs, blockquotes, hr, fenced code blocks, GFM pipe tables,
// unordered/ordered lists, inline code, bold, italic, links (doc-relative & https), and bundled diagrams.

const BUNDLED_IMAGES = new Set(["hyshys-demo-flow.png", "nordveil-overview.png"]);
const DOC_LINK = /^(?:\.{1,2}\/)*(?:docs\/)?([^/#?]+)\.md(?:[#?].*)?$/i;

function renderInline(text: string, docNames: readonly string[], keyPrefix: string): ReactNode[] {
  const out: ReactNode[] = [];
  let rest = text;
  let idx = 0;

  while (rest.length > 0) {
    // Inline code
    const codeMatch = /^`([^`]+)`/.exec(rest);
    if (codeMatch) {
      out.push(
        <code key={`${keyPrefix}-c-${idx++}`} className="md-code">
          {codeMatch[1]}
        </code>,
      );
      rest = rest.slice(codeMatch[0].length);
      continue;
    }
    // Bold
    const boldMatch = /^\*\*([^*]+)\*\*/.exec(rest);
    if (boldMatch) {
      out.push(
        <strong key={`${keyPrefix}-b-${idx++}`}>
          {renderInline(boldMatch[1], docNames, `${keyPrefix}-b-${idx}`)}
        </strong>,
      );
      rest = rest.slice(boldMatch[0].length);
      continue;
    }
    // Italic
    const italMatch = /^\*([^*\s][^*]*?)\*/.exec(rest);
    if (italMatch) {
      out.push(
        <em key={`${keyPrefix}-i-${idx++}`}>
          {renderInline(italMatch[1], docNames, `${keyPrefix}-i-${idx}`)}
        </em>,
      );
      rest = rest.slice(italMatch[0].length);
      continue;
    }
    // Link [label](href)
    const linkMatch = /^\[([^\]]+)\]\(([^)]+)\)/.exec(rest);
    if (linkMatch) {
      const label = linkMatch[1];
      const href = linkMatch[2].trim();
      if (/^https?:\/\//i.test(href)) {
        out.push(
          <a key={`${keyPrefix}-a-${idx++}`} href={href} target="_blank" rel="noreferrer">
            {label}
          </a>,
        );
      } else {
        const dm = DOC_LINK.exec(href);
        const stem = dm?.[1].toLowerCase();
        if (stem && docNames.includes(stem)) {
          out.push(
            <a key={`${keyPrefix}-a-${idx++}`} href={`#/docs/${stem}`}>
              {label}
            </a>,
          );
        } else {
          out.push(<Fragment key={`${keyPrefix}-t-${idx++}`}>{label}</Fragment>);
        }
      }
      rest = rest.slice(linkMatch[0].length);
      continue;
    }
    // Plain chunk up to next special token
    const next = rest.search(/[`*[]/);
    if (next === -1) {
      out.push(rest);
      break;
    }
    if (next === 0) {
      out.push(rest[0]);
      rest = rest.slice(1);
    } else {
      out.push(rest.slice(0, next));
      rest = rest.slice(next);
    }
  }
  return out;
}

function splitTableRow(line: string): string[] {
  let s = line.trim();
  if (s.startsWith("|")) s = s.slice(1);
  if (s.endsWith("|")) s = s.slice(0, -1);
  return s.split("|").map((cell) => cell.trim());
}

function isSeparatorRow(line: string): boolean {
  const cells = splitTableRow(line);
  return cells.length > 0 && cells.every((c) => /^:?-{2,}:?$/.test(c));
}

export function Markdown({ children, docNames = [] }: { children: string; docNames?: readonly string[] }) {
  const lines = children.replace(/\r\n/g, "\n").split("\n");
  const blocks: ReactNode[] = [];
  let i = 0;

  while (i < lines.length) {
    const line = lines[i];

    // Blank line
    if (line.trim() === "") {
      i++;
      continue;
    }

    // Fenced code block
    if (/^```/.test(line.trim())) {
      const codeLines: string[] = [];
      i++;
      while (i < lines.length && !/^```/.test(lines[i].trim())) {
        codeLines.push(lines[i]);
        i++;
      }
      i++;
      blocks.push(
        <pre key={`pre-${i}`} className="code">
          <code>{codeLines.join("\n")}</code>
        </pre>,
      );
      continue;
    }

    // Standalone image ![alt](src)
    const imgMatch = /^!\[([^\]]*)\]\(([^)]+)\)\s*$/.exec(line.trim());
    if (imgMatch) {
      const alt = imgMatch[1];
      const src = imgMatch[2].trim();
      const base = src.split("/").pop() ?? "";
      if (BUNDLED_IMAGES.has(base)) {
        blocks.push(
          <figure key={`img-${i}`} className="md-figure">
            <img src={`/img/${base}`} alt={alt} />
            {alt && <figcaption className="hint">{alt}</figcaption>}
          </figure>,
        );
      } else if (alt) {
        blocks.push(
          <p key={`img-${i}`} className="hint">
            {alt}
          </p>,
        );
      }
      i++;
      continue;
    }

    // Horizontal rule
    if (/^---+\s*$/.test(line.trim())) {
      blocks.push(<hr key={`hr-${i}`} className="md-hr" />);
      i++;
      continue;
    }

    // Heading
    const hm = /^(#{1,4})\s+(.+?)\s*$/.exec(line);
    if (hm) {
      const level = hm[1].length;
      const content = renderInline(hm[2], docNames, `h-${i}`);
      if (level === 1) blocks.push(<h2 key={`h-${i}`} className="md-h1">{content}</h2>);
      else if (level === 2) blocks.push(<h3 key={`h-${i}`} className="md-h2">{content}</h3>);
      else if (level === 3) blocks.push(<h4 key={`h-${i}`} className="md-h3">{content}</h4>);
      else blocks.push(<h4 key={`h-${i}`} className="md-h4">{content}</h4>);
      i++;
      continue;
    }

    // Pipe table
    if (line.includes("|") && i + 1 < lines.length && isSeparatorRow(lines[i + 1])) {
      const head = splitTableRow(line);
      const rows: string[][] = [];
      i += 2;
      while (i < lines.length && lines[i].includes("|") && lines[i].trim() !== "") {
        rows.push(splitTableRow(lines[i]));
        i++;
      }
      blocks.push(
        <div key={`tbl-${i}`} className="scroll">
          <table>
            <thead>
              <tr>
                {head.map((cell, ci) => (
                  <th key={ci}>{renderInline(cell, docNames, `th-${i}-${ci}`)}</th>
                ))}
              </tr>
            </thead>
            <tbody>
              {rows.map((row, ri) => (
                <tr key={ri}>
                  {head.map((_, ci) => (
                    <td key={ci} className="wrap-cell">
                      {renderInline(row[ci] ?? "", docNames, `td-${i}-${ri}-${ci}`)}
                    </td>
                  ))}
                </tr>
              ))}
            </tbody>
          </table>
        </div>,
      );
      continue;
    }

    // Blockquote
    if (line.trim().startsWith(">")) {
      const qLines: string[] = [];
      while (i < lines.length && lines[i].trim().startsWith(">")) {
        qLines.push(lines[i].trim().replace(/^>\s?/, ""));
        i++;
      }
      blocks.push(
        <blockquote key={`bq-${i}`} className="md-quote">
          {renderInline(qLines.join(" "), docNames, `bq-${i}`)}
        </blockquote>,
      );
      continue;
    }

    // Unordered list
    if (/^[-*]\s+/.test(line.trim())) {
      const items: string[] = [];
      while (i < lines.length && /^[-*]\s+/.test(lines[i].trim())) {
        items.push(lines[i].trim().replace(/^[-*]\s+/, ""));
        i++;
      }
      blocks.push(
        <ul key={`ul-${i}`} className="md-list">
          {items.map((item, li) => (
            <li key={li}>{renderInline(item, docNames, `ul-${i}-${li}`)}</li>
          ))}
        </ul>,
      );
      continue;
    }

    // Ordered list
    if (/^\d+\.\s+/.test(line.trim())) {
      const items: string[] = [];
      while (i < lines.length && /^\d+\.\s+/.test(lines[i].trim())) {
        items.push(lines[i].trim().replace(/^\d+\.\s+/, ""));
        i++;
      }
      blocks.push(
        <ol key={`ol-${i}`} className="md-list">
          {items.map((item, li) => (
            <li key={li}>{renderInline(item, docNames, `ol-${i}-${li}`)}</li>
          ))}
        </ol>,
      );
      continue;
    }

    // Paragraph
    const pLines: string[] = [];
    while (
      i < lines.length &&
      lines[i].trim() !== "" &&
      !/^```/.test(lines[i].trim()) &&
      !/^#{1,4}\s+/.test(lines[i]) &&
      !/^[-*]\s+/.test(lines[i].trim()) &&
      !/^\d+\.\s+/.test(lines[i].trim()) &&
      !lines[i].trim().startsWith(">") &&
      !/^---+\s*$/.test(lines[i].trim()) &&
      !/^!\[[^\]]*\]\([^)]+\)\s*$/.test(lines[i].trim())
    ) {
      pLines.push(lines[i].trim());
      i++;
    }
    if (pLines.length > 0) {
      blocks.push(<p key={`p-${i}`}>{renderInline(pLines.join(" "), docNames, `p-${i}`)}</p>);
    }
  }

  return <div className="md">{blocks}</div>;
}
