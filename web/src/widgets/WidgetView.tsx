import { createContext, useContext, useLayoutEffect, useMemo, useRef, useState, type CSSProperties } from 'react';
import { Group, Stack, Text, useComputedColorScheme } from '@mantine/core';
import { useTranslation } from 'react-i18next';
import { Field } from '../blocks/form/Field';
import type { Schema } from '../blocks/form/schema';
import { useCover } from '../lib/covers';
import type { Data } from '../lib/catalog.gen';
import type { OutField, Widget } from '../lib/protocol.gen';
import { Port, type BlockPort } from '../screen/port';
import { ActionButton } from '../ui/actions/ActionButton';
import { Pending } from '../ui/Pending';
import { Value } from '../ui/Value';
import { lay } from './lay';
import { useShader } from './shader';
import { contrast, materialOf, sound, worn } from './skin';
import s from './widgets.module.css';

// WidgetSize is the size of the card a widget is drawn in, such as 2x1; without one it takes its first size.
export const WidgetSize = createContext<string | undefined>(undefined);

// AA is the least contrast of text over a skin; below it the text gets a backing of the page's color. The plain skin
// is the theme's, whose contrast deck checks on save.
const AA = 4.5;

type Series = { label?: string; values?: (number | null)[] };

// Image is a picture of deck's files; another address is not read.
function Image({ at, alt }: { at: string; alt: string }) {
  const src = useCover(at);
  return src ? <img className={s.image} src={src} alt={alt} /> : null;
}

// Line is a series as a line of its values, its lowest at the foot.
function Line({ label, values }: { label?: string; values: number[] }) {
  const lo = Math.min(...values);
  const span = Math.max(...values) - lo || 1;
  const at = values.map((v, i) => `${values.length > 1 ? (i / (values.length - 1)) * 100 : 50},${36 - ((v - lo) / span) * 32 - 2}`).join(' ');
  return (
    <svg className={s.series} viewBox="0 0 100 36" preserveAspectRatio="none" role="img" aria-label={label} data-series={label}>
      <polyline points={at} fill="none" stroke="currentColor" strokeWidth={2} vectorEffect="non-scaling-stroke" />
    </svg>
  );
}

// Shown is one value of out by its type: a series as a line, an image, a list of its items, yes or no, a moment or
// a number in the device's locale, or text.
function Shown({ f, v }: { f: OutField; v: unknown }) {
  const { t } = useTranslation();
  if (v === null || v === undefined || v === '') return <Text span inherit c="dimmed">—</Text>;
  if (f.series) {
    const line = v as Series;
    const values = (line.values ?? []).filter((x): x is number => typeof x === 'number');
    return values.length ? <Line label={line.label} values={values} /> : <Text span inherit c="dimmed">—</Text>;
  }
  if (f.contentMediaType && typeof v === 'string') return <Image at={v} alt={f.title ?? ''} />;
  if (f.type === 'array' && Array.isArray(v)) {
    const item = f.items ?? { name: f.name };
    return <ul className={s.list}>{v.map((x, i) => <li key={i}><Shown f={item} v={x} /></li>)}</ul>;
  }
  if (f.type === 'boolean') return <>{v ? t('Yes') : t('No')}</>;
  if (f.format === 'date-time') return <Value v={v} s={{ format: 'datetime' }} />;
  if (f.type === 'number') return <Value v={v} s={{ format: 'number' }} />;
  return <Value v={v} s={{}} />;
}

// Label is the title deck gives a field, in the owner's language; a field with none shows no label, never its name.
function Label({ f }: { f: OutField }) {
  return f.title ? <Text className={s.text} size="xs" c="dimmed" truncate>{f.title}</Text> : null;
}

// WidgetView draws a widget node: its out, in and actions laid by the roles of its size on a surface that wears its
// skin, or the theme's plain skin when it has none or a broken one.
export function WidgetView({ id, title, widget, d, port }: { id: string; title?: string; widget: Widget; d?: Data; port?: BlockPort }) {
  const { t } = useTranslation();
  const asked = useContext(WidgetSize);
  const size = asked && widget.sizes.includes(asked) ? asked : widget.sizes[0];
  const laid = useMemo(() => lay(widget, size), [widget, size]);
  const values = (d?.value && typeof d.value === 'object' ? d.value : {}) as Record<string, unknown>;
  const state = typeof values.state === 'string' ? values.state : undefined;
  const look = worn(widget.skin, state);
  const skin = sound(widget.skin) ? widget.skin : undefined;
  const material = look ? materialOf(look) : undefined;
  // The picture of the skin made for this size, else the one for every size, laid over the fill under the frost.
  const layer = (skin?.layers?.find((l) => l.size === size) ?? skin?.layers?.find((l) => !l.size))?.picture;
  const over = [material?.['--surface-over'], layer && `url(${JSON.stringify(layer)}) center / cover no-repeat`].filter(Boolean);
  const style = (over.length ? { ...material, '--surface-over': over.join(', ') } : material) as CSSProperties | undefined;
  const lookKey = JSON.stringify(material ?? null);
  const [given, setGiven] = useState<Record<string, unknown>>({});
  const ref = useRef<HTMLDivElement>(null);
  const [backed, setBacked] = useState(false);
  const scheme = useComputedColorScheme('light');
  useLayoutEffect(() => {
    setBacked(!!material && !!ref.current && contrast(ref.current) < AA);
  }, [lookKey, scheme]);
  const states = Object.keys(skin?.states ?? {});
  const first = widget.out.find((f) => f.type === 'number');
  const amount = first && typeof values[first.name] === 'number' ? (values[first.name] as number) : 0;
  // A shader's or a picture's colors are not known to deck, so the text over one keeps its backing.
  const shader = useShader(ref, skin?.shader, { state: state ? states.indexOf(state) + 1 : 0, value01: Math.min(1, Math.max(0, amount)) });
  const schema = (widget.in ?? {}) as Schema;
  let body;
  if (!d) body = <Pending />;
  else if (d.state === 'error') body = <Text c="red" size="sm" data-widget-error>{t('The source failed')}</Text>;
  else if (d.state === 'empty') body = <Text c="dimmed" size="sm" data-empty>{d.empty || t('Nothing here')}</Text>;
  else {
    body = (
      <>
        {laid.lead.map((f) => (
          <div key={f.name} className={s.lead} data-out={f.name} data-role="lead">
            <div className={s.value}><Shown f={f} v={values[f.name]} /></div>
            <Label f={f} />
          </div>
        ))}
        {laid.lines.map((f) => (
          <div key={f.name} className={s.line} data-out={f.name} data-role="line">
            <Label f={f} />
            <div className={s.value}><Shown f={f} v={values[f.name]} /></div>
          </div>
        ))}
      </>
    );
  }
  return (
    <Port.Provider value={port}>
      <div ref={ref} className={s.widget} style={style} data-surface="widget" data-widget-view={id} data-size={size}
        data-skin={look ? 'own' : 'plain'} data-state={state} data-backed={backed || shader.at === 'drawing' || !!layer || undefined}
        data-layer={layer}
        data-shader={shader.at} data-shader-why={shader.why} data-shader-ms={shader.ms}>
        {title && <Text className={s.text} fw={600} size="sm" truncate data-widget-title>{title}</Text>}
        <Stack gap={6} className={s.body}>{body}</Stack>
        {laid.inputs.length > 0 && (
          <Stack gap={4} className={s.inputs}>
            {laid.inputs.map((name) => (
              <Field key={name} name={name} schema={schema.properties?.[name] ?? {}} value={given[name]} files={[]} readOnly={false}
                required={!!schema.required?.includes(name)} onValue={(v) => setGiven((g) => ({ ...g, [name]: v }))} onFiles={() => undefined} />
            ))}
          </Stack>
        )}
        {laid.actions.length > 0 && (
          <Group gap={6} wrap="wrap" data-actions>
            {laid.actions.map((a, i) => <ActionButton key={`${a.label}-${i}`} act={a} params={laid.inputs.length ? given : undefined} />)}
          </Group>
        )}
      </div>
    </Port.Provider>
  );
}
