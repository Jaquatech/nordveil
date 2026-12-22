import { useState } from "react";
import { columnPath, linear, niceScale } from "./chartData";
import { useWidth } from "./ChartParts";
import { formatPercent, pct } from "./anonModel";
import { countsOf, maxTotal, stackSegments, statusInfo, STATUSES, sumCounts, type FilledBucket } from "./dqModel";

const HEIGHT = 260;
const LEFT = 48;
const RIGHT = 12;
const TOP = 12;
const BOTTOM = 30;
const LABEL_WIDTH = 104; // room for one x label ("2026-12-01 13:00"), so labels never overlap
const PERCENT_TICKS = [0, 25, 50, 75, 100];

interface Tip {
  x: number;
  y: number;
  item: FilledBucket;
}

// stackPath is a plain column segment, with a square top.
function stackPath(x0: number, x1: number, y0: number, y1: number): string {
  return `M${x0},${y0} V${y1} H${x1} V${y0} Z`;
}

// DqChart draws one stacked column per time bucket, in count or in percent of the column. When onSelect is given,
// clicking a column selects it; an empty column cannot be selected.
export function DqChart({
  items,
  mode,
  field,
  selected,
  onSelect,
}: {
  items: FilledBucket[];
  mode: "count" | "percent";
  field: string | null;
  selected: string | null;
  onSelect?: (item: FilledBucket) => void;
}) {
  const { ref, width } = useWidth<HTMLDivElement>();
  const [tip, setTip] = useState<Tip | null>(null);

  const scale = mode === "percent" ? { lo: 0, hi: 100, ticks: PERCENT_TICKS } : niceScale(0, maxTotal(items, field), 4);
  const plotWidth = Math.max(40, width - LEFT - RIGHT);
  const plotHeight = HEIGHT - TOP - BOTTOM;
  const band = plotWidth / Math.max(1, items.length);
  const y = (v: number) => linear(v, scale.lo, scale.hi, TOP + plotHeight, TOP);
  const cx = (i: number) => LEFT + (i + 0.5) * band;
  const columnWidth = Math.min(band * 0.7, 44);
  const stride = Math.max(1, Math.ceil(LABEL_WIDTH / band));

  return (
    <div className="chart-wrap" ref={ref}>
      {width > 0 && items.length > 0 && (
        <svg className="chart" width={width} height={HEIGHT} viewBox={`0 0 ${width} ${HEIGHT}`} role="group" aria-label="Messages over time by data quality status">
          {scale.ticks.map((t) => (
            <g key={t}>
              <line className="grid" x1={LEFT} x2={width - RIGHT} y1={y(t)} y2={y(t)} />
              <text x={LEFT - 8} y={y(t) + 4} textAnchor="end">
                {mode === "percent" ? `${t}%` : t}
              </text>
            </g>
          ))}
          <line className="axis" x1={LEFT} x2={width - RIGHT} y1={y(0)} y2={y(0)} />
          {items.map((item, i) => (
            <g key={`c${i}`}>
              {item.label === selected && !item.empty && (
                <rect className="chart-selected" x={LEFT + i * band} y={TOP} width={band} height={plotHeight} />
              )}
              {i % stride === 0 && (
                <text x={cx(i)} y={HEIGHT - 10} textAnchor="middle">
                  {item.label}
                </text>
              )}
              {stackSegments(countsOf(item, field), mode, y).map((s) => (
                <path
                  key={s.status}
                  fill={statusInfo(s.status).color}
                  d={
                    s.round
                      ? columnPath(cx(i) - columnWidth / 2, cx(i) + columnWidth / 2, s.y0, s.y1)
                      : stackPath(cx(i) - columnWidth / 2, cx(i) + columnWidth / 2, s.y0, s.y1)
                  }
                />
              ))}
            </g>
          ))}
          {items.map((item, i) => {
            const counts = countsOf(item, field);
            const total = sumCounts(counts);
            const detail = STATUSES.map((s) => `${s.label} ${counts[s.key]} (${formatPercent(pct(counts[s.key], total))})`).join(", ");
            const show = () => setTip({ x: cx(i), y: y(total === 0 ? 0 : mode === "percent" ? 100 : total), item });
            const pick = () => {
              if (onSelect && !item.empty) onSelect(item);
            };
            return (
              <rect
                key={`h${i}`}
                className="hit"
                x={LEFT + i * band}
                y={TOP}
                width={band}
                height={plotHeight}
                tabIndex={0}
                role={onSelect ? "button" : undefined}
                aria-label={`${item.label}: ${total} ${field === null ? "messages" : "values"}. ${detail}`}
                aria-pressed={onSelect ? item.label === selected : undefined}
                style={{ cursor: onSelect && !item.empty ? "pointer" : "default" }}
                onMouseEnter={show}
                onFocus={show}
                onMouseLeave={() => setTip(null)}
                onBlur={() => setTip(null)}
                onClick={pick}
                onKeyDown={(e) => {
                  if (e.key === "Enter" || e.key === " ") {
                    e.preventDefault();
                    pick();
                  }
                }}
              />
            );
          })}
        </svg>
      )}
      {tip && <StackTip tip={tip} field={field} width={width} />}
    </div>
  );
}

// StackTip shows the counts and percentages of a column. A message column has no skipped values.
function StackTip({ tip, field, width }: { tip: Tip; field: string | null; width: number }) {
  const counts = countsOf(tip.item, field);
  const total = sumCounts(counts);
  const x = Math.min(Math.max(tip.x, 110), Math.max(110, width - 110));
  return (
    <div className="chart-tip" role="tooltip" style={{ left: x, top: tip.y }}>
      <b>
        {tip.item.label} · {total} {field === null ? (total === 1 ? "message" : "messages") : total === 1 ? "value" : "values"}
      </b>
      {STATUSES.filter((s) => field !== null || s.key !== "skipped").map((s) => (
        <span key={s.key}>
          {s.label}: {counts[s.key]} ({formatPercent(pct(counts[s.key], total))})
        </span>
      ))}
    </div>
  );
}

// DqLegend names each colour, so the chart never relies on colour alone.
export function DqLegend() {
  return (
    <ul className="legend" aria-label="Legend">
      {STATUSES.map((s) => (
        <li key={s.key}>
          <i style={{ background: s.color }} aria-hidden="true" />
          {s.label}
        </li>
      ))}
    </ul>
  );
}
