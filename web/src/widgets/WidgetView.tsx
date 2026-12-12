import { useContext, useEffect, useLayoutEffect, useRef, useState, type CSSProperties, type RefObject } from 'react';
import { Text } from '@mantine/core';
import type { Widget } from '../lib/protocol.gen';
import { Drawn, useNodes } from '../protocol/ProtocolView';
import { Port, type BlockPort } from '../screen/port';
import { useShader } from './shader';
import { WidgetSize } from './size';
import { materialOf, worn } from './skin';
import s from './widgets.module.css';

// useFit is how many of the blocks in box, in their order, fit its height: at least one, measured again on a resize.
function useFit(box: RefObject<HTMLDivElement | null>, count: number) {
  const [shown, setShown] = useState(count);
  const [tick, setTick] = useState(0);
  useLayoutEffect(() => {
    const el = box.current;
    if (!el || shown !== count) return;
    const bottom = el.getBoundingClientRect().bottom + 1;
    const over = [...el.children].findIndex((c) => c.getBoundingClientRect().bottom > bottom);
    if (over >= 0) setShown(Math.max(over, 1));
  }, [box, count, shown, tick]);
  useEffect(() => {
    const el = box.current;
    if (!el) return;
    // A block hidden has no size of its own to change; any other change measures every block again. The first size
    // each reports is the one the layout effect measured already, and a card hidden whole, of no size, keeps its own.
    const sizes = new WeakMap<Element, string>();
    const ro = new ResizeObserver((all) => {
      let moved = false;
      for (const e of all) {
        if (!e.contentRect.width && !e.contentRect.height && !(e.target as HTMLElement).hidden) continue;
        const now = `${e.contentRect.width}x${e.contentRect.height}`;
        const was = sizes.get(e.target);
        sizes.set(e.target, now);
        if (was !== undefined && was !== now && (e.target === el || !(e.target as HTMLElement).hidden)) moved = true;
      }
      if (!moved) return;
      setShown(count);
      setTick((t) => t + 1);
    });
    ro.observe(el);
    for (const c of el.children) ro.observe(c);
    return () => ro.disconnect();
  }, [box, count]);
  return Math.min(shown, count);
}

// WidgetView draws a widget node: its blocks in their order, those that fit the card's height, a chart over the room
// left below, on a surface that wears its skin, or the theme's plain skin when it has none or a broken one.
export function WidgetView({ id, title, widget, blocks, port }: { id: string; title?: string; widget: Widget; blocks: string[]; port?: BlockPort }) {
  const asked = useContext(WidgetSize);
  const size = asked && widget.sizes.includes(asked) ? asked : widget.sizes[0];
  const nodes = useNodes();
  const look = worn(widget.skin);
  const skin = widget.skin;
  const material = look ? materialOf(look) : undefined;
  // The picture deck keeps for this size, else the one for every size, laid over the fill under the glow.
  const layer = (skin?.layers?.find((l) => l.size === size) ?? skin?.layers?.find((l) => !l.size))?.picture;
  const over = [material?.['--surface-over'], layer && `url(${JSON.stringify(layer)}) center / cover no-repeat`].filter(Boolean);
  const style = (over.length ? { ...material, '--surface-over': over.join(', ') } : material) as CSSProperties | undefined;
  const ref = useRef<HTMLDivElement>(null);
  const box = useRef<HTMLDivElement>(null);
  const shown = useFit(box, blocks.length);
  // A shader's or a picture's colors are not known to deck, so the text over one keeps its backing.
  const shader = useShader(ref, skin?.shader, { state: 0, value01: 0 });
  return (
    <Port.Provider value={port}>
      <div ref={ref} className={s.widget} style={style} data-surface="widget" data-widget-view={id} data-size={size}
        data-skin={look ? 'own' : 'plain'} data-backed={shader.at === 'drawing' || !!layer || undefined}
        data-layer={layer}
        data-shader={shader.at} data-shader-why={shader.why} data-shader-ms={shader.ms}>
        {title && <Text className={s.text} fw="var(--mantine-font-weight-medium)" size="sm" truncate data-widget-title>{title}</Text>}
        <div ref={box} className={s.blocks} data-widget-blocks={shown}>
          {blocks.map((b, i) => (
            <div key={b} className={s.slot} hidden={i >= shown} data-kind={nodes[b]?.kind}><Drawn id={b} /></div>
          ))}
        </div>
      </div>
    </Port.Provider>
  );
}
