import { useMemo } from 'react';
import { flushSync } from 'react-dom';
import { liveRead } from '../lib/live';
import { still } from '../motion/still';
import { createStore, useStore } from '../lib/store';
import { closed, holdFor, picked, shown } from '../screen/place';
import { readEarly } from '../screen/useScreen';

// Route is a screen and its parameters: #/p/<project>/<screen>[/<record>][?name=value&…], deck's own without p/;
// the old address of Look, #/deck/look, is the tab Look of Settings.
export interface Route {
  project?: string;
  screen: string;
  record?: number;
  params?: Record<string, string>;
}

export function parse(hash: string): Route {
  const [path, query = ''] = hash.replace(/^#\/?/, '').split('?');
  const params = Object.fromEntries(new URLSearchParams(query));
  const [kind, a, b, c] = path.split('/').map(decodeURIComponent);
  const p = Object.keys(params).length ? { params } : {};
  if (kind === 'p' && a && b) return { project: a, screen: b, record: c ? Number(c) : undefined, ...p };
  if (kind === 'deck' && a === 'look') return { screen: 'settings', params: { ...params, tab: 'Look' } };
  if (kind === 'deck' && a) return { screen: a, record: b ? Number(b) : undefined, ...p };
  return { screen: 'apps', ...p };
}

export function href(r: Route): string {
  const path = '#/' + (r.project ? 'p/' + encodeURIComponent(r.project) : 'deck') + '/' + encodeURIComponent(r.screen) + (r.record ? '/' + r.record : '');
  const query = new URLSearchParams(Object.entries(r.params ?? {}).filter(([k, v]) => v !== '' || picked(r, k))).toString();
  return query ? path + '?' + query : path;
}

// The trail holds the addresses visited in this tab, so the back button shows only where there is a way back.
let trail: string[] = [location.hash || '#/'];
const route = createStore(parse(location.hash));

// moving is the module whose card grows into its screen, or its screen back into the card, while the move shows.
let moving: string | undefined;
export const isMoving = () => moving !== undefined;
const settles = new Set<() => void>();

// settled runs f once the move shown now is over, at once when none is; it gives the way to call it off.
export function settled(f: () => void): () => void {
  if (moving === undefined) {
    f();
    return () => undefined;
  }
  settles.add(f);
  return () => { settles.delete(f); };
}

type Transitions = Document & { startViewTransition?: (f: () => void) => { finished?: Promise<void> } };

// onToday says the address is Today's, kept from before: the desktop with Today unfolded over it. spec: SCR-023
export const onToday = (r: Route) => !r.project && r.screen === 'cockpit';

// onDesktop says the address shows the desktop of widgets.
export const onDesktop = (r: Route) => !r.project && (r.screen === 'apps' || onToday(r));

// named gives an element the name of the move, or takes it; the card and the screen wear it in turn, set on the page
// alone so the move draws nothing of the frame again.
const named = (el: Element | null | undefined, on: boolean) => {
  if (el instanceof HTMLElement) el.style.viewTransitionName = on ? 'module' : '';
};
const cardOf = (project: string) => document.querySelector(`[data-app-tile] > a[data-app="${CSS.escape(project)}"]`)?.parentElement;
const viewOf = () => document.querySelector('[data-module-view]');

// shows counts the addresses shown, so only the last move takes the root's mark of its direction away.
let shows = 0;
const root = document.documentElement;

// show draws a new address; between the tiles and a module the card and the screen pass into each other, where the
// browser can and the owner keeps the motion.
function show(r: Route) {
  const mine = ++shows;
  const was = route.get();
  const card = onDesktop(was) && r.project && !r.record ? r.project : onDesktop(r) && was.project ? was.project : undefined;
  const doc = document as Transitions;
  if (!card || !doc.startViewTransition || still()) {
    viewOf()?.removeAttribute('data-grown');
    route.set(r);
    return;
  }
  // The card grows at once into the module's frame; its screen's read goes beside it and streams into the frame.
  const opens = !!r.project;
  if (opens) readEarly(r);
  moving = card;
  root.dataset.move = opens ? 'open' : 'close';
  named(opens ? cardOf(card) : viewOf(), true);
  const move = doc.startViewTransition(() => {
    named(opens ? cardOf(card) : viewOf(), false);
    flushSync(() => route.set(r));
    named(opens ? viewOf() : cardOf(card), true);
    if (opens) viewOf()?.setAttribute('data-grown', '');
  });
  void move.finished?.finally(() => {
    named(cardOf(card), false);
    named(viewOf(), false);
    if (moving === card) {
      moving = undefined;
      settles.forEach((f) => f());
      settles.clear();
    }
    if (mine === shows) delete root.dataset.move;
  });
}

window.addEventListener('hashchange', () => {
  const now = location.hash || '#/';
  if (trail.length > 1 && trail[trail.length - 2] === now) trail = trail.slice(0, -1);
  else if (trail[trail.length - 1] !== now) trail = [...trail, now];
  const r = parse(now);
  shown(r);
  show(r);
});

export const useRoute = () => useStore(route);

// placeOf is the screen an address shows, its parameters left out: what a frame around the screen draws by.
const placeOf = (r: Route) => `${r.project ?? ''}/${r.screen}/${r.record ?? ''}`;

// usePlace is the address without its parameters, drawn again only when the screen changes, not a dialog or a tab.
export function usePlace(): Route {
  const key = useStore(route, placeOf);
  return useMemo(() => {
    const { project, screen, record } = route.get();
    return { project, screen, record };
  }, [key]);
}

// useToday is the address while it is Today's, undefined elsewhere: the island draws by it alone.
export const useToday = () => useStore(route, (r) => (onToday(r) ? r : undefined));

// follow calls f with the address now and each time the part select picks changes, drawing nothing.
export function follow<S>(select: (r: Route) => S, f: (r: Route) => void): () => void {
  let last = select(route.get());
  f(route.get());
  return route.subscribe(() => {
    const now = select(route.get());
    if (now === last) return;
    last = now;
    f(route.get());
  });
}

// followPlace calls f with the address now and each time its screen or the tab open on it changes.
export const followPlace = (f: (r: Route) => void) => follow((r) => placeOf(r) + '?' + (r.params?.tab ?? ''), f);
// useParam is one parameter of the address, drawn again only when it changes.
export const useParam = (name: string) => useStore(route, (r) => r.params?.[name]);
export const useCanGoBack = () => useStore(route, () => trail.length) > 1;

// movers hear the owner pick a screen by a button or a link, the screen shown too, so what covers it steps aside.
const movers = new Set<() => void>();
export const onMove = (f: () => void) => (movers.add(f), () => { movers.delete(f); });
const moved = () => movers.forEach((f) => f());
document.addEventListener('click', (e) => { if ((e.target as Element | null)?.closest?.('a[href^="#/"]')) moved(); });

export function go(r: Route) {
  holdFor(r, route.get());
  location.hash = href(r);
  moved();
}

// followShows moves this device to the screen the master shows on it: a show after the first read. spec: MST-035
export function followShows(): () => void {
  let seen: number | undefined;
  return liveRead<{ id: number; address: string }>('deck.shown_get', {}, (s) => {
    const first = seen === undefined;
    seen = s.id;
    if (!first && s.id && s.address) go(parse(s.address));
  });
}

export function back() {
  history.back();
}

const withParam = (name: string, value: string | null): Route => {
  const r = route.get();
  const params = { ...(r.params ?? {}) };
  if (value === null || value === '' && !picked(r, name)) delete params[name];
  else params[name] = value;
  return { ...r, params: Object.keys(params).length ? params : undefined };
};

// setParam changes one parameter of the current address in a new step of the history; null removes it.
export function setParam(name: string, value: string | null) {
  location.hash = href(withParam(name, value));
}

// dropParam removes a parameter: back in the history when the step before is the address without it. A dialog closed
// takes the params it was opened with along.
export function dropParam(name: string) {
  let r = withParam(name, null);
  if (name === 'dialog') r = closed(r);
  const to = href(r);
  if (trail.length > 1 && trail[trail.length - 2] === to) {
    history.back();
    return;
  }
  trail = [...trail.slice(0, -1), to];
  location.replace(to);
}
