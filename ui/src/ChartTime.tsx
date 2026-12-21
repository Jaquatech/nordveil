import { useId, useState } from "react";
import type { ChartItem } from "./chartData";
import { columnPath, linear, niceScale } from "./chartData";
import { ChartTip, recordsText, useWidth, type Tip } from "./ChartParts";

const HEIGHT = 240;
const LEFT = 56;
const RIGHT = 12;
const TOP = 12;
const BOTTOM = 30;
const LABEL_WIDTH = 76; // room for one x label, so labels never overlap

// TimeChart draws one column per time bucket, or a line with markers. A gap (no value) breaks the line.
export function TimeChart({ items, kind, title }: { items: ChartItem[]; kind: "column" | "line"; title: string }) {
  const { ref, width } = useWidth<HTMLDivElement>();
  const [tip, setTip] = useState<Tip | null>(null);
  const gradId = useId();
  const values = items.flatMap((i) => (i.value === null ? [] : [i.value]));
  const scale = niceScale(Math.min(...values, 0), Math.max(...values, 0), 4);

  const plotWidth = Math.max(40, width - LEFT - RIGHT);
  const plotHeight = HEIGHT - TOP - BOTTOM;
  const band = plotWidth / Math.max(1, items.length);
  const y = (v: number) => linear(v, scale.lo, scale.hi, TOP + plotHeight, TOP);
  const cx = (i: number) => LEFT + (i + 0.5) * band;
  const columnWidth = Math.min(band * 0.6, 40);
  const stride = Math.max(1, Math.ceil(LABEL_WIDTH / band));

  // The line and area are built per contiguous run of values; a gap breaks both.
  const base = y(0);
  let line = "";
  let area = "";
  let runStartX = 0;
  let lastX = 0;
  let pen = false;
  items.forEach((item, i) => {
    if (item.value === null) {
      if (pen) area += `L${lastX},${base} L${runStartX},${base} Z `;
      pen = false;
      return;
    }
    const px = cx(i);
    const py = y(item.value);
    if (!pen) {
      line += `M${px},${py} `;
      area += `M${px},${py} `;
      runStartX = px;
    } else {
      line += `L${px},${py} `;
      area += `L${px},${py} `;
    }
    lastX = px;
    pen = true;
  });
  if (pen) area += `L${lastX},${base} L${runStartX},${base} Z`;

  return (
    <div className="chart-wrap" ref={ref}>
      {width > 0 && items.length > 0 && (
        <svg className="chart" width={width} height={HEIGHT} viewBox={`0 0 ${width} ${HEIGHT}`} role="img" aria-label={title}>
          {kind === "line" && area !== "" && (
            <defs>
              <linearGradient id={gradId} x1="0" y1="0" x2="0" y2="1">
                <stop offset="0%" stopColor="#2563d9" stopOpacity="0.2" />
                <stop offset="100%" stopColor="#2563d9" stopOpacity="0" />
              </linearGradient>
            </defs>
          )}
          {scale.ticks.map((t) => (
            <g key={t}>
              <line className="grid" x1={LEFT} x2={width - RIGHT} y1={y(t)} y2={y(t)} />
              <text x={LEFT - 8} y={y(t) + 4} textAnchor="end">
                {t}
              </text>
            </g>
          ))}
          <line className="axis" x1={LEFT} x2={width - RIGHT} y1={y(0)} y2={y(0)} />
          {items.map((item, i) =>
            i % stride === 0 ? (
              <text key={`x${i}`} x={cx(i)} y={HEIGHT - 10} textAnchor="middle">
                {item.label}
              </text>
            ) : null,
          )}
          {kind === "column" &&
            items.map((item, i) =>
              item.value !== null && item.value !== 0 ? (
                <path
                  key={`c${i}`}
                  className="mark"
                  d={columnPath(cx(i) - columnWidth / 2, cx(i) + columnWidth / 2, y(0), y(item.value))}
                />
              ) : null,
            )}
          {kind === "line" && area !== "" && <path d={area} fill={`url(#${gradId})`} />}
          {kind === "line" && line !== "" && <path className="line" d={line} />}
          {kind === "line" &&
            items.map((item, i) =>
              item.value !== null ? <circle key={`p${i}`} className="mark" cx={cx(i)} cy={y(item.value)} r={4} /> : null,
            )}
          {items.map((item, i) => {
            const top = item.value === null ? TOP : y(item.value);
            const detail = `${item.valueText} · ${recordsText(item.records)}`;
            const show = () => setTip({ x: cx(i), y: Math.min(top, y(0)), title: item.label, detail });
            return (
              <rect
                key={`h${i}`}
                className="hit"
                x={LEFT + i * band}
                y={TOP}
                width={band}
                height={plotHeight}
                tabIndex={0}
                aria-label={`${item.label}: ${detail}`}
                onMouseEnter={show}
                onFocus={show}
                onMouseLeave={() => setTip(null)}
                onBlur={() => setTip(null)}
              />
            );
          })}
        </svg>
      )}
      <ChartTip tip={tip} width={width} />
    </div>
  );
}
