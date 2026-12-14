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
// openers are, by the trail, where in it the screen of each address was opened from by a button or a menu. spec: SCR-014
let openers: (number | undefined)[] = [undefined];
// opening marks the next address as opened from the one shown; leaving is where a step back to the opener lands.
let opening = false;
let leaving: number | undefined;

// moving is the move shown now, a number of show; undefined when none is.
let moving: number | undefined;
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

// placeOf is the screen an address shows, its parameters left out: what a frame around the screen draws by.
const placeOf = (r: Route) => `${r.project ?? ''}/${r.screen}/${r.record ?? ''}`;

// named gives an element a name of the move, or takes it, set on the page alone so the move draws nothing again.
const named = (el: Element | null | undefined, name: string) => {
  if (el instanceof HTMLElement) el.style.viewTransitionName = name;
};
const cardOf = (project: string) => document.querySelector(`[data-app-tile] > a[data-app="${CSS.escape(project)}"]`)?.parentElement;
const viewOf = () => document.querySelector('[data-module-view]');
const mainOf = () => document.querySelector('[data-main]');

// shows counts the addresses shown, so only the last move takes the root's mark of its kind away; want is the last.
let shows = 0;
let want = route.get();
const root = document.documentElement;

// The kind of a move: a card grows into its module's screen or back, a step back slides in from the start, a record
// opened from the end, any other screen fades into the next. spec: QUA-018
type Kind = 'open' | 'close' | 'back' | 'in' | 'fade';

// show draws a new address; a new screen comes by one view transition of its kind, where the browser can and the owner
// keeps the motion, and its blocks do not rise under it. A parameter alone, a dialog or a tab, draws only the screen.
function show(r: Route, back: boolean) {
  const mine = ++shows;
  const was = route.get();
  want = r;
  const doc = document as Transitions;
  if (placeOf(was) === placeOf(r)) {
    route.set(r);
    return;
  }
  if (!doc.startViewTransition || still()) {
    viewOf()?.removeAttribute('data-moved');
    route.set(r);
    return;
  }
  const card = onDesktop(was) && r.project && !r.record ? r.project : onDesktop(r) && was.project ? was.project : undefined;
  const kind: Kind = card ? (r.project ? 'open' : 'close') : back ? 'back' : r.record && !was.record ? 'in' : 'fade';
  // A card grows at once into the module's frame; its screen's read goes beside it and streams into the frame.
  if (kind === 'open') readEarly(r);
  // The card and the screen wear the name module in turn; any other move names the column of the screen.
  const from = () => (kind === 'open' ? cardOf(card!) : kind === 'close' ? viewOf() : mainOf());
  const to = () => (kind === 'open' ? viewOf() : kind === 'close' ? cardOf(card!) : mainOf());
  const name = card ? 'module' : 'screen';
  moving = mine;
  root.dataset.move = kind;
  named(from(), name);
  const move = doc.startViewTransition(() => {
    named(from(), '');
    flushSync(() => route.set(want));
    named(to(), name);
    viewOf()?.setAttribute('data-moved', '');
  });
  void move.finished?.finally(() => {
    if (card) named(cardOf(card), '');
    named(viewOf(), '');
    named(mainOf(), '');
    if (moving === mine) {
      moving = undefined;
      settles.forEach((f) => f());
      settles.clear();
    }
    if (mine === shows) delete root.dataset.move;
  });
}

window.addEventListener('hashchange', () => {
  const now = location.hash || '#/';
  const r = parse(now);
  const top = trail.length - 1;
  const at = leaving !== undefined && trail[leaving] === now ? leaving : top > 0 && trail[top - 1] === now ? top - 1 : -1;
  const back = at >= 0;
  if (back) {
    trail = trail.slice(0, at + 1);
    openers = openers.slice(0, at + 1);
  } else if (trail[top] !== now) {
    // Another state of one screen keeps the way back of the screen.
    const same = placeOf(parse(trail[top])) === placeOf(r);
    openers = [...openers, opening && !same ? top : same ? openers[top] : undefined];
    trail = [...trail, now];
  }
  opening = false;
  leaving = undefined;
  shown(r);
  show(r, back);
});

export const useRoute = () => useStore(route);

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
// useOpened says the screen shown was opened from another in this tab, which a step back returns to.
export const useOpened = () => useStore(route, () => openers[openers.length - 1] !== undefined);

// opens marks the move to r as opened from the screen shown, so its way back returns here.
export function opens(r: Route) {
  if (href(r) !== location.hash) opening = true;
}

// movers hear the owner pick a screen by a button or a link, the screen shown too, so what covers it steps aside.
const movers = new Set<() => void>();
export const onMove = (f: () => void) => (movers.add(f), () => { movers.delete(f); });
const moved = () => movers.forEach((f) => f());
document.addEventListener('click', (e) => { if ((e.target as Element | null)?.closest?.('a[href^="#/"]')) moved(); });

export function go(r: Route) {
  holdFor(r, route.get());
  opens(r);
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

// backOut returns to the screen the one shown was opened from, over the states of the screen between.
export function backOut() {
  const at = openers[openers.length - 1];
  if (at === undefined) return back();
  leaving = at;
  history.go(at - (trail.length - 1));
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
