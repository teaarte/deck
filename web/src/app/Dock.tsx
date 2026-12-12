import { useEffect, useLayoutEffect, useRef, useState, type ReactNode, type RefObject } from 'react';
import { Menu, Tooltip, UnstyledButton } from '@mantine/core';
import { IconCalendarStats, IconHome, IconLayoutGrid, IconSettings, IconSparkles } from '@tabler/icons-react';
import { useTranslation } from 'react-i18next';
import { entryHref } from '../apps/Tile';
import type { MenuEntry } from '../hooks/useMenu';
import { usePhone } from '../hooks/usePhone';
import { useMenuOf } from '../screen/menu';
import { useWidget } from '../lib/widget';
import { Deki, poseOf, useMascot, useMasterName } from '../ui/deki/Deki';
import { NamedIcon } from '../ui/NamedIcon';
import { ISLAND } from './Island';
import { ModuleMark } from './ModuleHead';
import { href, onDesktop, usePlace } from './router';
import { enter, flip, leave, play } from '../motion/animate';
import { still } from '../motion/still';
import { useFollow } from './useChatLayout';
import { control, glyph } from '../theme/scales';
import s from './dock.module.css';

// waitsFirst orders the modules that wait for the owner before those that only run.
const waitsFirst = (a: MenuEntry, b: MenuEntry) => Number(!!b.asks) - Number(!!a.asks);

// useKeyboard says a text field has the focus, so a phone's keyboard is up.
function useKeyboard(on: boolean) {
  const [up, setUp] = useState(false);
  useEffect(() => {
    if (!on) return;
    const check = () => setUp(!!(document.activeElement as HTMLElement | null)?.matches?.('input:not([type=checkbox], [type=radio], [type=range], [type=button]), textarea, [contenteditable="true"]'));
    document.addEventListener('focusin', check);
    document.addEventListener('focusout', check);
    return () => { document.removeEventListener('focusin', check); document.removeEventListener('focusout', check); };
  }, [on]);
  return on && up;
}

// Room is how wide the screen's column the dock stands in is, and the widths its parts take as laid out on the scales:
// an icon and a divider each with the gap after it, the gap and the dock's own padding.
interface Room { width: number; item: number; line: number; gap: number; pad: number }

// widths reads what the parts of the dock take, from the dock's own icon of the desktop and its last divider.
function widths(dock: HTMLElement, width: number): Room | undefined {
  const item = dock.querySelector<HTMLElement>('[data-dock-home]');
  const line = dock.querySelector<HTMLElement>(':scope > [data-dock-line]');
  if (!item || !line || !width) return undefined;
  const px = (el: Element, k: string) => parseFloat(getComputedStyle(el).getPropertyValue(k)) || 0;
  const gap = px(dock, 'column-gap');
  return { width, item: item.offsetWidth + gap, line: line.offsetWidth + px(line, 'margin-left') + px(line, 'margin-right') + gap,
    gap, pad: px(dock, 'padding-left') + px(dock, 'padding-right') };
}

// useRoom follows the column and the dock's icon, whose size follows the Look's font.
function useRoom(at: RefObject<HTMLElement | null>) {
  const [room, setRoom] = useState<Room>();
  useEffect(() => {
    const dock = at.current;
    const column = dock?.parentElement?.querySelector<HTMLElement>(':scope > [data-main]');
    const home = dock?.querySelector('[data-dock-home]');
    if (!dock || !column || !home) return;
    const o = new ResizeObserver(() => setRoom((was) => {
      const now = widths(dock, column.clientWidth);
      return now && was && Object.keys(now).every((k) => now[k as keyof Room] === was[k as keyof Room]) ? was : now;
    }));
    o.observe(column);
    o.observe(home);
    return () => o.disconnect();
  }, [at]);
  return room;
}

// useGrow shows an icon of the active part coming and going in its place; useSmooth moves the others round it. Held
// still (motion/still.ts) it is a cut. spec: SCR-039
function useGrow(at: RefObject<HTMLElement | null>, leaving: boolean, onGone: () => void) {
  useLayoutEffect(() => {
    const el = at.current;
    if (el && !leaving) enter(el);
  }, []);
  useLayoutEffect(() => {
    const el = at.current;
    if (!leaving) return;
    if (!el) return onGone();
    let live = true;
    leave(el).then(() => { if (live) onGone(); });
    return () => { live = false; el.getAnimations().forEach((a) => a.cancel()); };
  }, [leaving]);
}

// partsOf is where each part of the dock stands from its centre, by layout and not by a transform it moves by.
function partsOf(dock: HTMLElement) {
  const middle = dock.clientWidth / 2;
  const parts = new Map<Element, number>();
  for (const el of dock.children) {
    for (const part of getComputedStyle(el).display === 'contents' ? [...el.children] : [el]) {
      if (part instanceof HTMLElement) parts.set(part, part.offsetLeft + part.offsetWidth / 2 - middle);
    }
  }
  return parts;
}

// useSmooth moves the dock's parts from where they stood by transform and its edges by clip-path, so a change of its
// icons lays it out once; a narrower dock keeps its width until its edges have come in. spec: QUA-018
function useSmooth(at: RefObject<HTMLElement | null>, parts: string) {
  const was = useRef<{ width: number; parts: Map<Element, number> }>(undefined);
  const edges = useRef<Animation>(undefined);
  // A change of size the parts did not make (a font, a picture) is kept as it is, read once laid out.
  useEffect(() => {
    const dock = at.current;
    if (!dock) return;
    const o = new ResizeObserver(() => {
      if (!dock.style.minWidth) was.current = dock.offsetWidth ? { width: dock.offsetWidth, parts: partsOf(dock) } : undefined;
    });
    o.observe(dock);
    return () => o.disconnect();
  }, [at]);
  useLayoutEffect(() => {
    const dock = at.current;
    if (!dock) return;
    edges.current?.cancel();
    dock.style.minWidth = '';
    const width = dock.offsetWidth;
    const before = was.current;
    const narrower = !!before && !still() && width < before.width - 0.5;
    if (narrower) dock.style.minWidth = before.width + 'px';
    const parts = partsOf(dock);
    was.current = width ? { width, parts } : undefined;
    if (!before || !width || still()) return;
    for (const [part, x] of parts) {
      const from = before.parts.get(part);
      const r = part.getBoundingClientRect();
      if (from !== undefined) flip(part, new DOMRect(r.x + from - x, r.y, r.width, r.height), 'base');
    }
    const round = getComputedStyle(dock).borderRadius;
    const side = (w: number) => `inset(0 ${Math.abs(before.width - width) / 2 * w}px round ${round})`;
    if (width > before.width + 0.5) edges.current = play(dock, [{ clipPath: side(1) }, { clipPath: side(0) }], 'base');
    if (!narrower) return;
    const a = edges.current = play(dock, [{ clipPath: side(0) }, { clipPath: side(1) }], 'base', true);
    a?.finished.then(() => { if (edges.current !== a) return; dock.style.minWidth = ''; a.cancel(); }, () => undefined);
  }, [parts]);
}

// Grow holds an icon of the active part of the dock as it comes and goes.
function Grow({ leaving, onGone, children }: { leaving: boolean; onGone: () => void; children: ReactNode }) {
  const at = useRef<HTMLSpanElement>(null);
  useGrow(at, leaving, onGone);
  return <span ref={at} className={s.grow} data-dock-grow data-dock-leaving={leaving || undefined}>{children}</span>;
}

// Line is the divider before the active part, which comes and goes with it.
function Line({ leaving, onGone }: { leaving: boolean; onGone: () => void }) {
  const at = useRef<HTMLSpanElement>(null);
  useGrow(at, leaving, onGone);
  return <span ref={at} className={s.line} data-dock-line={leaving ? undefined : true} data-dock-leaving={leaving || undefined} aria-hidden />;
}

// Kept is a part of the dock as drawn: still there, or leaving until it has narrowed out.
interface Kept<T> { item: T; key: string; leaving: boolean; gone: () => void }

// useKept keeps what left the dock drawn, at its place, until its Grow has gone out.
function useKept<T>(now: T[], key: (x: T) => string): Kept<T>[] {
  const [left, setLeft] = useState<{ item: T; at: number }[]>([]);
  const [was, setWas] = useState(now);
  // What left is known in the same draw, so the dock never lays out once without it.
  if (was.map(key).join('|') !== now.map(key).join('|')) {
    const here = new Set(now.map(key));
    setWas(now);
    setLeft((l) => [...l.filter((x) => !here.has(key(x.item))),
      ...was.map((item, at) => ({ item, at })).filter((x) => !here.has(key(x.item)) && !l.some((y) => key(y.item) === key(x.item)))]);
  }
  const out: Kept<T>[] = now.map((item) => ({ item, key: key(item), leaving: false, gone: () => undefined }));
  for (const l of [...left].sort((a, b) => a.at - b.at)) {
    if (out.some((x) => x.key === key(l.item))) continue;
    const gone = () => setLeft((all) => all.filter((x) => key(x.item) !== key(l.item)));
    out.splice(Math.min(l.at, out.length), 0, { item: l.item, key: key(l.item), leaving: true, gone });
  }
  return out;
}

// Item is one icon of the dock: a link or a button, with a dot while its module runs and a badge of what waits.
function Item({ label, to, current, running, asks, onClick, children, data }: {
  label: string; to?: string; current?: boolean; running?: number; asks?: number; onClick?: () => void; children: ReactNode;
  data?: Record<string, string | boolean | undefined>;
}) {
  const { t } = useTranslation();
  const said = [label, asks ? t('Waiting for you: {{n}}', { n: asks }) : undefined].filter(Boolean).join(' · ');
  const body = (
    <>
      {children}
      {!!running && !asks && <span className={s.dot} data-running aria-hidden />}
      {!!asks && <span className={s.badge} data-asks={asks} aria-hidden>{asks > 99 ? '99+' : asks}</span>}
    </>
  );
  return (
    <Tooltip label={label} openDelay={300}>
      {to
        ? <a href={to} className={s.item} aria-label={said} aria-current={current ? 'page' : undefined} data-active={current || undefined} data-dock-item {...data}>{body}</a>
        : <UnstyledButton className={s.item} aria-label={said} onClick={onClick} data-dock-item {...data}>{body}</UnstyledButton>}
    </Tooltip>
  );
}

// Dock is deck's navigation at the foot of the screen's column: the desktop, the pinned and the active modules, those
// past what fits in one "+N", Deki and the gear. spec: SCR-039, DSCR-035
export function Dock({ open, hidden, onChat }: { open: boolean; hidden?: boolean; onChat: () => void }) {
  const { t } = useTranslation();
  const phone = usePhone();
  // The dock follows the modules, the pinned and the master, not the pulse of the menu.
  const projects = useMenuOf((m) => m.projects);
  const dock = useMenuOf((m) => m.dock);
  const master = useMenuOf((m) => m.master?.project);
  const route = usePlace();
  const name = useMasterName();
  const mascot = useMascot();
  // Deki's pose is the state of deck's one attention, which the island's widget reads.
  const attention = useWidget<{ state: string }>(ISLAND).value.state ?? 'idle';
  const at = useRef<HTMLElement>(null);
  const room = useRoom(at);
  useFollow(at);
  const keyboard = useKeyboard(!!phone);
  // wake plays the mascot's motion again as the pointer comes.
  const [wake, setWake] = useState(0);
  const byName = new Map(projects.map((p) => [p.project ?? '', p]));
  const pinned = dock.map((n) => byName.get(n)).filter((p): p is MenuEntry => !!p);
  const here = route.project && route.project !== master ? route.project : undefined;
  const active = projects.filter((p) => !dock.includes(p.project ?? '') && (p.running || p.asks || p.project === here));
  const fixed = 3 + pinned.length;
  const slots = room ? Math.max(0, Math.floor((room.width - room.pad - room.line * 2 + room.gap) / room.item) - fixed) : active.length;
  const fits = active.length <= slots;
  const kept = fits ? active : active.filter((p) => p.project === here).concat(active.filter((p) => p.project !== here)).slice(0, Math.max(0, slots - 1));
  const shown = active.filter((p) => kept.includes(p));
  const folded = active.filter((p) => !kept.includes(p)).sort(waitsFirst);
  const desktop = onDesktop(route);
  const drawn = useKept(shown, (p) => p.project ?? '');
  const lines = useKept(shown.length > 0 || folded.length > 0 ? ['line'] : [], (x) => x);
  useSmooth(at, [pinned.map((p) => p.project), lines.map((l) => l.leaving), drawn.map((p) => p.key + p.leaving), folded.length, !!(hidden || keyboard)].join(' '));
  const mark = (p: MenuEntry, data: Record<string, string>) => (
    <Item key={p.project} label={p.title} to={entryHref(p)} current={p.project === here} running={p.running} asks={p.asks} data={data}>
      <ModuleMark entry={p} />
    </Item>
  );
  return (
    <nav ref={at} className={s.dock} aria-label={t('Dock')} data-dock data-phone={phone || undefined} data-surface="panel"
      hidden={hidden || keyboard || undefined}>
      <Item label={t('Desktop')} to={href({ screen: 'apps' })} current={desktop} data={{ 'data-dock-home': true }}>
        <span className={s.glyph}><IconHome {...glyph('md')} /></span>
      </Item>
      {pinned.map((p) => mark(p, { 'data-dock-pinned': p.project ?? '' }))}
      {lines.map((l) => <Line key={l.key} leaving={l.leaving} onGone={l.gone} />)}
      {drawn.map((p) => (
        <Grow key={p.key} leaving={p.leaving} onGone={p.gone}>
          {mark(p.item, p.leaving ? {} : { 'data-dock-active': p.key })}
        </Grow>
      ))}
      {folded.length > 0 && (
        <Menu position="top" withinPortal shadow="md">
          <Menu.Target>
            <UnstyledButton className={s.item} aria-label={t('More modules: {{n}}', { n: folded.length })} data-dock-item data-dock-more={folded.length}>
              <span className={s.glyph}>+{folded.length}</span>
              {folded.some((p) => p.asks) && <span className={s.badge} data-asks aria-hidden>{folded.reduce((n, p) => n + (p.asks ?? 0), 0)}</span>}
            </UnstyledButton>
          </Menu.Target>
          <Menu.Dropdown p="2xs" data-dock-more-menu>
            {folded.map((p) => (
              <Menu.Item key={p.project} component="a" href={entryHref(p)} leftSection={<ModuleMark entry={p} />} data-dock-folded={p.project}
                rightSection={p.asks ? <span className={s.count}>{p.asks}</span> : p.running ? <span className={s.dotInline} aria-hidden /> : undefined}>
                {p.title}
              </Menu.Item>
            ))}
          </Menu.Dropdown>
        </Menu>
      )}
      <span className={s.line} data-dock-line aria-hidden />
      <span onPointerEnter={(e) => { if (e.pointerType === 'mouse') setWake((n) => n + 1); }} className={s.slot}>
        <Item label={t('Talk to {{name}}', { name })} onClick={onChat} data={{ 'data-dock-deki': true, 'data-chat-toggle': true, 'aria-expanded': String(open) }}>
          <span className={s.glyph}>{mascot ? <Deki pose={poseOf(attention)} size={control('sm')} wake={wake} /> : <IconSparkles {...glyph('md')} />}</span>
        </Item>
      </span>
      <Gear current={(!route.project && !desktop) || (!!route.project && route.project === master)} />
    </nav>
  );
}

// Gear is the menu of deck's screens: Today, menu_get's system groups and the arranging of the desktop. spec: SCR-040, DSCR-036
function Gear({ current }: { current: boolean }) {
  const { t } = useTranslation();
  const system = useMenuOf((m) => m.system);
  const route = usePlace();
  const said = t('Menu');
  return (
    <Menu position="top-end" withinPortal shadow="md">
      <Menu.Target>
        <UnstyledButton className={s.item} aria-label={said} title={said} aria-current={current ? 'page' : undefined}
          data-active={current || undefined} data-dock-item data-dock-gear>
          <span className={s.glyph}><IconSettings {...glyph('md')} /></span>
        </UnstyledButton>
      </Menu.Target>
      <Menu.Dropdown p="2xs" data-gear-menu>
        <Menu.Item component="a" href={href({ screen: 'cockpit' })} leftSection={<IconCalendarStats {...glyph('sm')} />} data-gear-item="today">
          {t('Today')}
        </Menu.Item>
        {system.map((g) => (
          <div key={g.key} data-gear-group={g.key}>
            <Menu.Divider />
            {g.title && <Menu.Label>{g.title}</Menu.Label>}
            {g.links.map((l) => {
              const at = (l.project ?? '') === (route.project ?? '') && l.name === route.screen;
              return (
                <Menu.Item key={(l.project ?? '') + '/' + l.name} component="a" href={href({ project: l.project, screen: l.name })}
                  leftSection={<NamedIcon name={l.icon} fallback={l.title} size="sm" />} aria-current={at ? 'page' : undefined}
                  data-gear-item={(l.project ? l.project + '/' : '') + l.name}>
                  {l.title}
                </Menu.Item>
              );
            })}
          </div>
        ))}
        <Menu.Divider />
        <Menu.Item component="a" href={href({ screen: 'apps', params: { arrange: '1' } })} leftSection={<IconLayoutGrid {...glyph('sm')} />} data-gear-item="arrange">
          {t('Arrange the desktop')}
        </Menu.Item>
      </Menu.Dropdown>
    </Menu>
  );
}
