import { useState } from "react";
import type { MeasureOp } from "./api";
import type { ChartItem } from "./chartData";
import { recordsText } from "./ChartParts";
import { formatValue } from "./format";

const PALETTE = ["#3b82f6", "#5cbf6e", "#a99be8", "#22b8cf", "#f59e0b", "#cbd5e1"];
const SIZE = 176;
const CX = SIZE / 2;
const CY = SIZE / 2;
const RADIUS = 64;
const STROKE = 22;
const CIRCUMFERENCE = 2 * Math.PI * RADIUS;
const MAX_SLICES = 6;

interface Slice {
  label: string;
  value: number;
  valueText: string;
  records: number;
  pct: number;
  color: string;
  len: number;
  offset: number;
}

// DonutChart draws a ring chart with a centered total and right-hand legend, rolling slices beyond 5 into "Other".
export function DonutChart({
  items,
  totalText,
  op,
  decimals,
  title,
}: {
  items: ChartItem[];
  totalText: string;
  op: MeasureOp;
  decimals: number | null;
  title: string;
}) {
  const [active, setActive] = useState<number | null>(null);
  const positive = items.filter((i) => i.value !== null && i.value > 0);
  if (positive.length === 0) {
    return <p className="hint">No positive values to show in a donut chart.</p>;
  }

  let grouped = positive;
  if (positive.length > MAX_SLICES) {
    const head = positive.slice(0, MAX_SLICES - 1);
    const tail = positive.slice(MAX_SLICES - 1);
    const otherValue = tail.reduce((sum, i) => sum + (i.value ?? 0), 0);
    const otherRecords = tail.reduce((sum, i) => sum + i.records, 0);
    grouped = [
      ...head,
      {
        key: "__other__",
        label: "Other",
        value: otherValue,
        valueText: formatValue(String(otherValue), op, decimals),
        records: otherRecords,
      },
    ];
  }

  const sum = grouped.reduce((s, i) => s + (i.value ?? 0), 0);
  let cursor = 0;
  const slices: Slice[] = grouped.map((item, idx) => {
    const value = item.value ?? 0;
    const share = sum > 0 ? value / sum : 0;
    const len = share * CIRCUMFERENCE;
    const slice: Slice = {
      label: item.label,
      value,
      valueText: item.valueText,
      records: item.records,
      pct: share * 100,
      color: PALETTE[idx % PALETTE.length],
      len,
      offset: -cursor,
    };
    cursor += len;
    return slice;
  });

  const focused = active !== null ? slices[active] : null;
  const centerValue = focused ? focused.valueText : totalText;
  const centerLabel = focused ? `${focused.pct.toFixed(1)}%` : "Total";

  return (
    <div className="donut-wrap">
      <svg
        className="donut-svg"
        width={SIZE}
        height={SIZE}
        viewBox={`0 0 ${SIZE} ${SIZE}`}
        role="img"
        aria-label={title}
      >
        <circle className="donut-track" cx={CX} cy={CY} r={RADIUS} strokeWidth={STROKE} fill="none" />
        <g transform={`rotate(-90 ${CX} ${CY})`}>
          {slices.map((s, idx) => {
            const isActive = active === idx;
            return (
              <circle
                key={`${s.label}-${idx}`}
                cx={CX}
                cy={CY}
                r={RADIUS}
                fill="none"
                stroke={s.color}
                strokeWidth={isActive ? STROKE + 4 : STROKE}
                strokeDasharray={`${Math.max(0, s.len - 1.5)} ${CIRCUMFERENCE}`}
                strokeDashoffset={s.offset}
                style={{
                  opacity: active === null || isActive ? 1 : 0.45,
                  cursor: "pointer",
                  transition: "opacity .15s, stroke-width .15s",
                }}
                tabIndex={0}
                aria-label={`${s.label}: ${s.valueText} (${s.pct.toFixed(1)}%), ${recordsText(s.records)}`}
                onMouseEnter={() => setActive(idx)}
                onFocus={() => setActive(idx)}
                onMouseLeave={() => setActive(null)}
                onBlur={() => setActive(null)}
              />
            );
          })}
        </g>
        <text className="donut-total" x={CX} y={CY - 2} textAnchor="middle">
          {centerValue}
        </text>
        <text className="donut-sub" x={CX} y={CY + 16} textAnchor="middle">
          {centerLabel}
        </text>
      </svg>

      <ul className="donut-legend">
        {slices.map((s, idx) => (
          <li
            key={`${s.label}-${idx}`}
            className={active === idx ? "active" : undefined}
            onMouseEnter={() => setActive(idx)}
            onMouseLeave={() => setActive(null)}
          >
            <i style={{ background: s.color }} />
            <span className="donut-name" title={s.label}>
              {s.label}
            </span>
            <b className="donut-val">{s.valueText}</b>
            <span className="donut-pct">{s.pct.toFixed(1)}%</span>
          </li>
        ))}
      </ul>
    </div>
  );
}
