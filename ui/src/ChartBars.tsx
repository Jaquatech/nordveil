import { useState } from "react";
import type { ChartItem } from "./chartData";
import { barPath, linear, niceScale } from "./chartData";
import { ChartTip, recordsText, useWidth, type Tip } from "./ChartParts";

const ROW = 28; // px per category
const BAR = 22; // bar thickness, at most 22px
const TOP = 4;
const AXIS = 28;
const MAX_BARS = 25;
const VALUE_ROOM = 64; // space right of the plot for a value label

// BarChart draws one horizontal bar per category, in the order received. Only the first 25 are drawn.
export function BarChart({ items, title }: { items: ChartItem[]; title: string }) {
  const { ref, width } = useWidth<HTMLDivElement>();
  const [tip, setTip] = useState<Tip | null>(null);
  const shown = items.slice(0, MAX_BARS);
  const values = shown.flatMap((i) => (i.value === null ? [] : [i.value]));
  const scale = niceScale(Math.min(...values, 0), Math.max(...values, 0), 4);

  const longest = Math.max(0, ...shown.map((i) => i.label.length));
  const labelWidth = Math.min(Math.max(72, longest * 7 + 8), Math.max(72, width * 0.4));
  const maxChars = Math.max(4, Math.floor((labelWidth - 8) / 7));
  const left = labelWidth + 8;
  const plotWidth = Math.max(40, width - left - VALUE_ROOM);
  const x = (v: number) => linear(v, scale.lo, scale.hi, left, left + plotWidth);
  const plotHeight = shown.length * ROW;
  const height = TOP + plotHeight + AXIS;

  return (
    <div className="chart-wrap" ref={ref}>
      {width > 0 && shown.length > 0 && (
        <svg className="chart" width={width} height={height} viewBox={`0 0 ${width} ${height}`} role="img" aria-label={title}>
          {scale.ticks.map((t) => (
            <g key={t}>
              <line className="grid" x1={x(t)} x2={x(t)} y1={TOP} y2={TOP + plotHeight} />
              <text x={x(t)} y={height - 8} textAnchor="middle">
                {t}
              </text>
            </g>
          ))}
          <line className="axis" x1={x(0)} x2={x(0)} y1={TOP} y2={TOP + plotHeight} />
          {shown.map((item, i) => {
            const rowY = TOP + i * ROW;
            const barY = rowY + (ROW - BAR) / 2;
            const label = item.label.length > maxChars ? `${item.label.slice(0, maxChars - 1)}…` : item.label;
            const detail = `${item.valueText} · ${recordsText(item.records)}`;
            const end = item.value === null ? x(0) : x(item.value);
            const above = item.value === null || item.value >= 0;
            const showTip = () => setTip({ x: end, y: rowY, title: item.label, detail });
            return (
              <g key={i}>
                <text x={left - 8} y={barY + BAR / 2 + 4} textAnchor="end">
                  {label}
                </text>
                {item.value !== null && Math.abs(end - x(0)) >= 0.5 && (
                  <path className="mark" d={barPath(x(0), end, barY, BAR)} />
                )}
                <text x={above ? end + 6 : end - 6} y={barY + BAR / 2 + 4} textAnchor={above ? "start" : "end"}>
                  {item.valueText}
                </text>
                <rect
                  className="hit"
                  x={0}
                  y={rowY}
                  width={width}
                  height={ROW}
                  tabIndex={0}
                  aria-label={`${item.label}: ${detail}`}
                  onMouseEnter={showTip}
                  onFocus={showTip}
                  onMouseLeave={() => setTip(null)}
                  onBlur={() => setTip(null)}
                />
              </g>
            );
          })}
        </svg>
      )}
      <ChartTip tip={tip} width={width} />
      {items.length > MAX_BARS && (
        <p className="hint">
          Showing the top {MAX_BARS} of {items.length} groups.
        </p>
      )}
    </div>
  );
}
