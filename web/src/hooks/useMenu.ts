import type { MenuGet } from '../lib/frame.gen';
import { createContext, useContext } from 'react';
import { useLiveRead } from './useLiveRead';

// Menu is what deck.menu_get gives: the pulse, deck's screens, the projects of the side, the master and the foot.
export type Menu = MenuGet;
export type MenuEntry = Menu['deck'];
// Pulse is what waits for the owner, runs and fails in the workspace, and the first line of Today.
export type Pulse = Menu['pulse'];
export type MenuGroup = Menu['system'][number];
export type ScreenLink = MenuEntry['screens'][number];

const EMPTY: Menu = { pulse: { asks: 0, errors: 0, failed: 0, notes: 0 }, deck: { title: 'deck', screens: [] }, projects: [], system: [], language: '', dock: [] };

// entryOf is the entry of a project in the menu, deck's own without one.
export const entryOf = (m: Menu, project?: string) =>
  !project ? m.deck : m.projects.find((x) => x.project === project) ?? (m.master?.project === project ? m.master : undefined);

// screenOf is a screen of the project's own entry, deck's without one, so deck's and the master's of one name differ.
export const screenOf = (m: Menu, project: string | undefined, screen: string) => {
  const e = entryOf(m, project);
  return [...(e?.screens ?? []), ...(e?.extra ?? [])].find((x) => x.name === screen);
};

// MenuContext is the menu the shell read, for the parts of a screen that count what it shows.
export const MenuContext = createContext<Menu>(EMPTY);
export const useMenuData = () => useContext(MenuContext);

// useMenu is the menu of deck, kept fresh.
export const useMenu = () => useLiveRead<Menu>('deck.menu_get', {}, EMPTY);

// Place is a screen to open, of a project or of deck.
export type Place = ScreenLink & { project?: string };

// placesOf are the module's own screens, its files and settings left to its menu; deck's and the master's are one row,
// menu_get's system groups.
export function placesOf(m: Menu, project?: string): Place[] {
  if (!project || project === m.master?.project) {
    const deck = new Set(m.system.flatMap((g) => g.links).filter((l) => !l.project).map((l) => l.title));
    // A master's tab named as one of deck's takes the master's name.
    return m.system.flatMap((g) => g.links.map((l) => !l.project || !deck.has(l.title) ? l
      : { ...l, title: g.links.length === 1 ? g.title ?? l.title : `${g.title} · ${l.title}` }));
  }
  const e = entryOf(m, project);
  return e ? e.screens.map((l) => ({ ...l, project })) : [];
}

// isPlace is whether the route stands on the place.
export const isPlace = (p: Place, project: string | undefined, screen: string) => p.name === screen && (p.project ?? '') === (project ?? '');
