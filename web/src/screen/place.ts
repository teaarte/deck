import type { Route } from '../app/router';

// LOCAL are the parameters only the client reads: tab, inner tab, dialog, a new topic of the chat, the size of a card
// a widget fills, the tiles opened to be placed and the item a focus list shows first.
const LOCAL = ['tab', 'sub', 'dialog', 'chat', 'widget', 'edit', 'focus'];

// screenOf names a screen without its params.
const screenOf = (r: Route) => [r.project ?? '', r.screen, r.record ?? ''].join('/');

// picks are the params the filters of the side panel of a screen set, by the screen; a pick reads it again in place.
const picks = new Map<string, Set<string>>();
export const pickParams = (r: Route, params: string[]) => picks.set(screenOf(r), new Set(params));
// A pick of the side panel empty is the owner's pick of all, which the address keeps: without it the default holds.
export const picked = (r: Route, name: string) => picks.get(screenOf(r))?.has(name) === true;
// kept are the params the filters of the blocks of a screen set, by the screen: a pick reads it again in place too.
const kept = new Map<string, Set<string>>();
export const keepParam = (r: Route, name: string) => kept.set(screenOf(r), new Set([...(kept.get(screenOf(r)) ?? []), name]));

// held are the params a button gave the dialog it opened on its own screen, by the screen: only the dialog reads them,
// so the screen stays drawn as they come and go with it.
const held = new Map<string, Set<string>>();

// drawn counts the dialogs on the screens shown by name: params given to a dialog not drawn, one its when hides, draw
// the screen again with them.
const drawn = new Map<string, number>();
export function drawDialog(name: string) {
  drawn.set(name, (drawn.get(name) ?? 0) + 1);
  return () => {
    const n = (drawn.get(name) ?? 1) - 1;
    if (n > 0) drawn.set(name, n);
    else drawn.delete(name);
  };
}
const without = (r: Route, names?: Set<string>): Route =>
  names ? { ...r, params: Object.fromEntries(Object.entries(r.params ?? {}).filter(([k]) => !names.has(k))) } : r;

// serverParams are the parameters the screen is drawn with; those only the client reads stay out.
export function serverParams(r: Route): Record<string, string> | undefined {
  const out = Object.fromEntries(Object.entries(r.params ?? {}).filter(([k]) => !LOCAL.includes(k)));
  return Object.keys(out).length ? out : undefined;
}

// screenKey names the screen as the server draws it: a change of a tab or a dialog does not draw it again, a card of
// another size does.
const screenKey = (r: Route) => {
  const params = { ...serverParams(r), ...(r.params?.widget ? { widget: r.params.widget } : {}) };
  return screenOf(r) + '?' + new URLSearchParams(Object.entries(params).filter(([k, v]) => v !== '' || picked(r, k))).toString();
};

// placeKey is the key of a screen but for the picks of its side panel and its blocks: the screen stays drawn while
// they change.
export const placeKey = (r: Route) => screenKey(without(without(without(r, picks.get(screenOf(r))), kept.get(screenOf(r))), held.get(screenOf(r))));

// wholeKey is the key of a screen as it is read whole: the params of its open dialog read only the dialog.
export const wholeKey = (r: Route) => screenKey(without(r, held.get(screenOf(r))));

// shown forgets the params held for a dialog once its screen shows without one.
export const shown = (r: Route) => { if (!r.params?.dialog) held.delete(screenOf(r)); };

// holdFor keeps the params a button inside the dialog open on now gives it: the screen is read again with them, the
// dialog stays open.
export function holdFor(r: Route, now: Route) {
  if (!r.params?.dialog || screenOf(r) !== screenOf(now)) return;
  const mine = Object.keys(r.params).filter((k) => !LOCAL.includes(k) && r.params![k] !== now.params?.[k]);
  if (r.params.dialog === now.params?.dialog) held.delete(screenOf(r));
  else if (mine.length && drawn.has(r.params.dialog)) held.set(screenOf(r), new Set(mine));
}

// closed is the address of a dialog closed, without the params it was opened with.
export function closed(r: Route): Route {
  const out = without(r, held.get(screenOf(r)));
  held.delete(screenOf(r));
  return out;
}
