import { useLayoutEffect, useRef, useState } from 'react';
import { Text } from '@mantine/core';
import type { Data } from '../../lib/catalog.gen';
import { Line } from '../list';
import s from './diagram.module.css';
import { stroke } from '../../theme/scales';

type Node = NonNullable<Data['items']>[number];

const key = (v: unknown) => String(v);
// ARROW is the size of a link's arrowhead in the units of the lines' drawing: art, not a size of the scales.
const ARROW = 7;

// layers puts a node that leads to others left of them, a source one column before its nearest target; a node with
// no link stands apart.
function layers(items: Node[]) {
  const ids = new Set(items.map((n) => key(n.id)));
  const to = (n: Node) => (n.links ?? []).map(key).filter((t) => ids.has(t) && t !== key(n.id));
  const fed = new Set(items.flatMap(to));
  const linked = items.filter((n) => fed.has(key(n.id)) || to(n).length > 0);
  const depth = new Map(linked.map((n) => [key(n.id), 0]));
  // As many passes as nodes reach every depth of a chain; a loop stops there.
  for (let i = 0; i < linked.length; i++) {
    for (const n of linked) for (const t of to(n)) depth.set(t, Math.max(depth.get(t)!, depth.get(key(n.id))! + 1));
  }
  for (const n of linked) if (!fed.has(key(n.id))) depth.set(key(n.id), Math.min(...to(n).map((t) => depth.get(t)!)) - 1);
  const cols: Node[][] = [];
  for (const n of linked) (cols[Math.min(depth.get(key(n.id))!, linked.length)] ||= []).push(n);
  return { cols: cols.filter(Boolean), alone: items.filter((n) => !depth.has(key(n.id))), to };
}

type Box = { top: number; bottom: number };

// free is the height nearest to want at which a line crosses a column between its nodes, above or below them.
function free(nodes: Box[], want: number) {
  const m = 4;
  const edges = [-Infinity, ...nodes.toSorted((a, b) => a.top - b.top).flatMap((r) => [r.top, r.bottom]), Infinity];
  let best = want, far = Infinity;
  for (let i = 0; i < edges.length; i += 2) {
    const lo = edges[i], hi = edges[i + 1];
    const y = hi - lo < 2 * m ? (lo + hi) / 2 : Math.min(Math.max(want, lo + m), hi - m);
    if (Math.abs(y - want) < far) [best, far] = [y, Math.abs(y - want)];
  }
  return best;
}

// Diagram lays its nodes in columns by their links and draws each link as a curve; on a phone the nodes stand in one
// column and each says where it leads.
export function Diagram({ items }: { items: Node[] }) {
  const { cols, alone, to } = layers(items);
  const map = useRef<HTMLDivElement>(null);
  const [paths, setPaths] = useState<string[]>([]);
  const titles = new Map(items.map((n) => [key(n.id), n.title]));
  useLayoutEffect(() => {
    const el = map.current;
    if (!el) return;
    const draw = () => {
      const box = el.getBoundingClientRect();
      const at = (id: string) => el.querySelector(`[data-node="${CSS.escape(id)}"]`)?.getBoundingClientRect();
      const columns = [...el.querySelectorAll<HTMLElement>('[data-col]')].map((c) => ({
        box: c.getBoundingClientRect(),
        nodes: [...c.querySelectorAll('[data-node]')].map((x) => x.getBoundingClientRect()).map((r) => ({ top: r.top - box.top, bottom: r.bottom - box.top })),
      }));
      const out: string[] = [];
      for (const n of items) for (const t of to(n)) {
        const a = at(key(n.id)), b = at(t);
        if (!a || !b || a.right > b.left) continue;
        const x2 = b.left - box.left - 2, y2 = b.top + b.height / 2 - box.top;
        let x = a.right - box.left, y = a.top + a.height / 2 - box.top;
        let d = `M${x},${y}`;
        // A link that skips a column bends in the gap before it and crosses it between its nodes.
        const skipped = columns.filter((c) => c.box.left >= a.right && c.box.right <= b.left);
        skipped.forEach((c, i) => {
          const left = c.box.left - box.left, right = c.box.right - box.left, mid = (x + left) / 2;
          const yc = free(c.nodes, y + (y2 - y) / (skipped.length - i + 1));
          d += ` C${mid},${y} ${mid},${yc} ${left},${yc} L${right},${yc}`;
          [x, y] = [right, yc];
        });
        const mid = (x + x2) / 2;
        out.push(`${d} C${mid},${y} ${mid},${y2} ${x2},${y2}`);
      }
      setPaths(out);
    };
    draw();
    const seen = new ResizeObserver(draw);
    seen.observe(el);
    return () => seen.disconnect();
  }, [items]);
  const node = (n: Node) => {
    const leads = to(n).map((t) => titles.get(t)).filter(Boolean);
    return (
      <div key={key(n.id)} className={s.node} data-node={key(n.id)} data-tone={n.tone}>
        <Line it={n} quiet />
        {leads.length > 0 && <Text size="xs" c="dimmed" className={s.leads} data-leads>→ {leads.join(', ')}</Text>}
      </div>
    );
  };
  return (
    <div data-diagram>
      {cols.length > 0 && (
        <div ref={map} className={s.map} data-links={paths.length}>
          <svg className={s.lines} aria-hidden>
            <defs>
              <marker id="deck-diagram-arrow" viewBox="0 0 10 10" refX="9" refY="5" markerWidth={ARROW} markerHeight={ARROW} orient="auto-start-reverse">
                <path d="M0,0 L10,5 L0,10 z" fill="currentColor" />
              </marker>
            </defs>
            {paths.map((d, i) => <path key={i} d={d} fill="none" stroke="currentColor" style={{ strokeWidth: stroke }} markerEnd="url(#deck-diagram-arrow)" data-link />)}
          </svg>
          {cols.map((col, i) => <div key={i} className={s.col} data-col>{col.map(node)}</div>)}
        </div>
      )}
      {alone.length > 0 && <div className={s.alone}>{alone.map(node)}</div>}
    </div>
  );
}
