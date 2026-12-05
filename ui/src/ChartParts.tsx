import { useLayoutEffect, useRef, useState } from "react";

// Pieces shared by the SVG charts: the hover tooltip, the measured width and the record count wording.

export interface Tip {
  x: number; // px from the chart's left edge
  y: number; // px from the chart's top edge
  title: string;
  detail: string;
}

export function recordsText(n: number): string {
  return n === 1 ? "1 record" : `${n} records`;
}

// ChartTip shows a tooltip above a mark. It ignores the pointer so it never blocks the mark under it.
export function ChartTip({ tip, width }: { tip: Tip | null; width: number }) {
  if (!tip) return null;
  const x = Math.min(Math.max(tip.x, 80), Math.max(80, width - 80));
  return (
    <div className="chart-tip" role="tooltip" style={{ left: x, top: tip.y }}>
      <b>{tip.title}</b>
      <span>{tip.detail}</span>
    </div>
  );
}

// useWidth measures the width of the element it is attached to, and follows its resizes.
export function useWidth<T extends HTMLElement>() {
  const ref = useRef<T>(null);
  const [width, setWidth] = useState(0);
  useLayoutEffect(() => {
    const el = ref.current;
    if (!el) return;
    const update = () => setWidth(el.clientWidth);
    update();
    const observer = new ResizeObserver(update);
    observer.observe(el);
    return () => observer.disconnect();
  }, []);
  return { ref, width };
}
