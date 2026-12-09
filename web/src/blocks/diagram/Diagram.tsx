import { useLayoutEffect, useRef, useState } from 'react';
import { Text } from '@mantine/core';
import type { Data } from '../../lib/catalog.gen';
import { formatted } from '../../lib/format';
import { Line } from '../list';
import s from './diagram.module.css';

type Node = NonNullable<Data['items']>[number];

const key = (v: unknown) => String(v);

// layers puts a node that leads to others left of them; a node with no link stands apart.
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
  const cols: Node[][] = [];
  for (const n of linked) (cols[Math.min(depth.get(key(n.id))!, linked.length)] ||= []).push(n);
  return { cols: cols.filter(Boolean), alone: items.filter((n) => !depth.has(key(n.id))), to };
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
      const out: string[] = [];
      for (const n of items) for (const t of to(n)) {
        const a = at(key(n.id)), b = at(t);
        if (!a || !b || a.right > b.left) continue;
        const x1 = a.right - box.left, y1 = a.top + a.height / 2 - box.top;
        const x2 = b.left - box.left - 2, y2 = b.top + b.height / 2 - box.top;
        const mid = (x1 + x2) / 2;
        out.push(`M${x1},${y1} C${mid},${y1} ${mid},${y2} ${x2},${y2}`);
      }
      setPaths(out);
    };
    draw();
    const seen = new ResizeObserver(draw);
    seen.observe(el);
    return () => seen.disconnect();
  }, [items]);
  const node = (n: Node) => {
    const cron = (n.cron ?? []).map((c) => formatted(c, { format: 'cron' }));
    const leads = to(n).map((t) => titles.get(t)).filter(Boolean);
    return (
      <div key={key(n.id)} className={s.node} data-node={key(n.id)} data-tone={n.tone}>
        <Line it={{ ...n, meta: [...cron, n.meta].filter(Boolean).join(' · ') || undefined }} quiet />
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
              <marker id="deck-diagram-arrow" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto-start-reverse">
                <path d="M0,0 L10,5 L0,10 z" fill="currentColor" />
              </marker>
            </defs>
            {paths.map((d, i) => <path key={i} d={d} fill="none" stroke="currentColor" strokeWidth={1.5} markerEnd="url(#deck-diagram-arrow)" data-link />)}
          </svg>
          {cols.map((col, i) => <div key={i} className={s.col}>{col.map(node)}</div>)}
        </div>
      )}
      {alone.length > 0 && <div className={s.alone}>{alone.map(node)}</div>}
    </div>
  );
}
