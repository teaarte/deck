import { useLayoutEffect, useRef, useState, type ReactNode } from 'react';
import { useVirtualizer } from '@tanstack/react-virtual';
import { spacing, type Space } from '../theme/scales';

// LONG is how many items a list draws whole; a longer one draws only the rows near the view.
const LONG = 60;

// scroller is the nearest ancestor of el that scrolls, else the page.
export function scroller(el: HTMLElement | null): HTMLElement {
  for (let p = el?.parentElement; p; p = p.parentElement) {
    const y = getComputedStyle(p).overflowY;
    if ((y === 'auto' || y === 'scroll') && p.scrollHeight > p.clientHeight) return p;
  }
  return document.scrollingElement as HTMLElement;
}

// Virtual draws a long list of items in rows of columns, only the rows near the view, each measured as it draws; a
// grid takes as many columns of width, a CSS length, as fit. A short list draws whole.
export function Virtual<T>({ items, render, row, width, gap = 'xs', className, style }: {
  items: T[]; render: (it: T, i: number) => ReactNode; row: number; width?: string; gap?: Space | 0; className?: string;
  style?: React.CSSProperties;
}) {
  const box = useRef<HTMLDivElement>(null);
  const [columns, setColumns] = useState(1);
  const [margin, setMargin] = useState(0);
  const [between, setBetween] = useState(0);
  const space = gap === 0 ? 0 : spacing[gap];
  useLayoutEffect(() => {
    const el = box.current;
    if (!el) return;
    const fit = () => {
      const css = getComputedStyle(el);
      setColumns(width ? Math.max(1, css.gridTemplateColumns.split(' ').filter((c) => c.endsWith('px')).length) : 1);
      setBetween(parseFloat(css.rowGap) || 0);
      const s = scroller(el);
      setMargin(el.getBoundingClientRect().top - s.getBoundingClientRect().top + s.scrollTop);
    };
    fit();
    const o = new ResizeObserver(fit);
    o.observe(el);
    return () => o.disconnect();
  }, [width, space]);
  const rows = Math.ceil(items.length / columns);
  const v = useVirtualizer({
    count: items.length > LONG ? rows : 0, estimateSize: () => row + between, overscan: 4, scrollMargin: margin,
    getScrollElement: () => scroller(box.current),
  });
  const fill = width ? { display: 'grid', gridTemplateColumns: `repeat(auto-fill, minmax(${width}, 1fr))` } : undefined;
  if (items.length <= LONG) {
    return <div ref={box} className={className} style={{ ...style, ...fill, ...(width ? { gap: space } : {}) }}>{items.map(render)}</div>;
  }
  const grid = width ? { display: 'grid', gridTemplateColumns: `repeat(${columns}, minmax(0, 1fr))`, gap: space } : undefined;
  return (
    <div ref={box} className={className} style={{ ...style, ...fill, rowGap: space, height: v.getTotalSize(), position: 'relative' }} data-virtual>
      {v.getVirtualItems().map((r) => (
        <div key={r.key} ref={v.measureElement} data-index={r.index}
          style={{ position: 'absolute', top: 0, left: 0, right: 0, transform: `translateY(${r.start - v.options.scrollMargin}px)`, paddingBottom: space, ...grid }}>
          {items.slice(r.index * columns, r.index * columns + columns).map((it, j) => render(it, r.index * columns + j))}
        </div>
      ))}
    </div>
  );
}
