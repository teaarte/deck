import { useEffect, useLayoutEffect, useRef, useState, type ReactNode, type RefObject } from 'react';
import { Menu, Tooltip, UnstyledButton } from '@mantine/core';
import { IconCalendarStats, IconHome, IconLayoutGrid, IconSettings, IconSparkles } from '@tabler/icons-react';
import { useTranslation } from 'react-i18next';
import { entryHref } from '../apps/Apps';
import { useLiveRead } from '../hooks/useLiveRead';
import { useMenuData, type MenuEntry } from '../hooks/useMenu';
import { useLook } from '../theme/look';
import { Deki, poseOf, useMascot, useMasterName } from '../ui/deki/Deki';
import { NamedIcon } from '../ui/NamedIcon';
import { ModuleMark } from './ModuleHead';
import { href, onDesktop, still, useRoute } from './router';
import s from './dock.module.css';

// ITEM is the width an icon of the dock takes with the gap after it; LINE a divider's; PAD the dock's own padding.
const ITEM = 48;
const LINE = 9;
const PAD = 12;

// grow is how long, in ms, an icon or divider takes to widen into the dock or narrow out of it: the theme's token.
const grow = (el: Element) => parseFloat(getComputedStyle(el).getPropertyValue('--deck-duration-grow')) || 0;
const EASE = 'cubic-bezier(0.2, 0.8, 0.2, 1)';

// Attention is what the dock reads of deck's one attention: its state, for Deki's pose.
interface Attention { state: string; count: number }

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

// useRoom is how wide the screen's column the dock stands in is.
function useRoom(at: RefObject<HTMLElement | null>) {
  const [room, setRoom] = useState(0);
  useEffect(() => {
    const column = at.current?.parentElement?.querySelector<HTMLElement>(':scope > [data-main]');
    if (!column) return;
    const o = new ResizeObserver(() => setRoom(column.clientWidth));
    o.observe(column);
    return () => o.disconnect();
  }, [at]);
  return room;
}

// useGrow widens the element in from nothing as it comes and narrows it out as it goes, so the dock's width changes
// smoothly about its centre; under reduced motion or with the motion off it is a cut. spec: SCR-039
function useGrow(at: RefObject<HTMLElement | null>, gap: string, leaving: boolean, onGone: () => void) {
  const none = { width: '0px', marginInlineStart: gap, opacity: 0 };
  useLayoutEffect(() => {
    const el = at.current;
    if (!el || leaving || still()) return;
    const whole = { width: el.offsetWidth + 'px', marginInlineStart: getComputedStyle(el).marginInlineStart, opacity: 1 };
    el.animate([none, whole], { duration: grow(el), easing: EASE });
  }, []);
  useLayoutEffect(() => {
    const el = at.current;
    if (!leaving) return;
    if (!el || still()) return onGone();
    const a = el.animate([{ width: el.offsetWidth + 'px', marginInlineStart: getComputedStyle(el).marginInlineStart, opacity: 1 }, none],
      { duration: grow(el), easing: EASE, fill: 'forwards' });
    a.onfinish = onGone;
    return () => a.cancel();
  }, [leaving]);
}

// Grow holds an icon of the active part of the dock as it widens in and narrows out.
function Grow({ leaving, onGone, children }: { leaving: boolean; onGone: () => void; children: ReactNode }) {
  const at = useRef<HTMLSpanElement>(null);
  useGrow(at, '-4px', leaving, onGone);
  return <span ref={at} className={s.grow} data-dock-grow data-dock-leaving={leaving || undefined}>{children}</span>;
}

// Line is the divider before the active part, which comes and goes with it.
function Line({ leaving, onGone }: { leaving: boolean; onGone: () => void }) {
  const at = useRef<HTMLSpanElement>(null);
  useGrow(at, '-6px', leaving, onGone);
  return <span ref={at} className={s.line} data-dock-line={leaving ? undefined : true} data-dock-leaving={leaving || undefined} aria-hidden />;
}

// Kept is a part of the dock as drawn: still there, or leaving until it has narrowed out.
interface Kept<T> { item: T; key: string; leaving: boolean; gone: () => void }

// useKept keeps what left the dock drawn, at its place, until its Grow has narrowed it out.
function useKept<T>(now: T[], key: (x: T) => string): Kept<T>[] {
  const [left, setLeft] = useState<{ item: T; at: number }[]>([]);
  const was = useRef<T[]>(now);
  const keys = now.map(key).join('|');
  useLayoutEffect(() => {
    const here = new Set(now.map(key));
    const before = was.current;
    was.current = now;
    setLeft((l) => [...l.filter((x) => !here.has(key(x.item))),
      ...before.map((item, at) => ({ item, at })).filter((x) => !here.has(key(x.item)) && !l.some((y) => key(y.item) === key(x.item)))]);
  }, [keys]);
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
export function Dock({ phone, open, hidden, onChat }: { phone?: boolean; open: boolean; hidden?: boolean; onChat: () => void }) {
  const { t } = useTranslation();
  const menu = useMenuData();
  const route = useRoute();
  const name = useMasterName();
  const mascot = useMascot();
  const { motion } = useLook();
  const attention = useLiveRead<Attention>('deck.attention_get', {}, { state: 'idle', count: 0 });
  const at = useRef<HTMLElement>(null);
  const room = useRoom(at);
  const keyboard = useKeyboard(!!phone);
  // wake plays the mascot's motion again as the pointer comes.
  const [wake, setWake] = useState(0);
  const byName = new Map(menu.projects.map((p) => [p.project ?? '', p]));
  const pinned = menu.dock.map((n) => byName.get(n)).filter((p): p is MenuEntry => !!p);
  const here = route.project && route.project !== menu.master?.project ? route.project : undefined;
  const active = menu.projects.filter((p) => !menu.dock.includes(p.project ?? '') && (p.running || p.asks || p.project === here));
  const fixed = 3 + pinned.length;
  const slots = room ? Math.max(0, Math.floor((room - PAD - LINE * 2 + 4) / ITEM) - fixed) : active.length;
  const fits = active.length <= slots;
  const kept = fits ? active : active.filter((p) => p.project === here).concat(active.filter((p) => p.project !== here)).slice(0, Math.max(0, slots - 1));
  const shown = active.filter((p) => kept.includes(p));
  const folded = active.filter((p) => !kept.includes(p)).sort(waitsFirst);
  const desktop = onDesktop(route);
  const drawn = useKept(shown, (p) => p.project ?? '');
  const lines = useKept(shown.length > 0 || folded.length > 0 ? ['line'] : [], (x) => x);
  const mark = (p: MenuEntry, data: Record<string, string>) => (
    <Item key={p.project} label={p.title} to={entryHref(p)} current={p.project === here} running={p.running} asks={p.asks} data={data}>
      <ModuleMark entry={p} />
    </Item>
  );
  return (
    <nav ref={at} className={s.dock} aria-label={t('Dock')} data-dock data-phone={phone || undefined} data-surface="panel"
      hidden={hidden || keyboard || undefined}>
      <Item label={t('Desktop')} to={href({ screen: 'apps' })} current={desktop} data={{ 'data-dock-home': true }}>
        <span className={s.glyph}><IconHome size={20} /></span>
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
          <Menu.Dropdown p={4} miw={200} data-dock-more-menu>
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
          <span className={s.glyph}>{mascot ? <Deki pose={poseOf(attention.state)} size={36} still={!motion} wake={wake} /> : <IconSparkles size={20} />}</span>
        </Item>
      </span>
      <Gear current={(!route.project && !desktop) || (!!route.project && route.project === menu.master?.project)} />
    </nav>
  );
}

// Gear is the menu of deck's screens: Today, menu_get's system groups and the arranging of the desktop. spec: SCR-040, DSCR-036
function Gear({ current }: { current: boolean }) {
  const { t } = useTranslation();
  const menu = useMenuData();
  const route = useRoute();
  const said = t('Menu');
  return (
    <Menu position="top-end" withinPortal shadow="md">
      <Menu.Target>
        <UnstyledButton className={s.item} aria-label={said} title={said} aria-current={current ? 'page' : undefined}
          data-active={current || undefined} data-dock-item data-dock-gear>
          <span className={s.glyph}><IconSettings size={20} /></span>
        </UnstyledButton>
      </Menu.Target>
      <Menu.Dropdown p={4} miw={220} data-gear-menu>
        <Menu.Item component="a" href={href({ screen: 'cockpit' })} leftSection={<IconCalendarStats size={16} />} data-gear-item="today">
          {t('Today')}
        </Menu.Item>
        {menu.system.map((g) => (
          <div key={g.key} data-gear-group={g.key}>
            <Menu.Divider />
            {g.title && <Menu.Label>{g.title}</Menu.Label>}
            {g.links.map((l) => {
              const at = (l.project ?? '') === (route.project ?? '') && l.name === route.screen;
              return (
                <Menu.Item key={(l.project ?? '') + '/' + l.name} component="a" href={href({ project: l.project, screen: l.name })}
                  leftSection={<NamedIcon name={l.icon} fallback={l.title} size={16} />} aria-current={at ? 'page' : undefined}
                  data-gear-item={(l.project ? l.project + '/' : '') + l.name}>
                  {l.title}
                </Menu.Item>
              );
            })}
          </div>
        ))}
        <Menu.Divider />
        <Menu.Item component="a" href={href({ screen: 'apps', params: { arrange: '1' } })} leftSection={<IconLayoutGrid size={16} />} data-gear-item="arrange">
          {t('Arrange the desktop')}
        </Menu.Item>
      </Menu.Dropdown>
    </Menu>
  );
}
