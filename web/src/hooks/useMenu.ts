import type { MenuGet } from '../lib/frame.gen';
import { createContext, useContext } from 'react';
import i18n from '../lib/i18n';
import { useLiveRead } from './useLiveRead';

// Menu is what deck.menu_get gives: the pulse, deck's screens, the projects of the side, the master and the foot.
export type Menu = MenuGet;
export type MenuEntry = Menu['deck'];
// Pulse is what waits for the owner, runs and fails in the workspace, and the first line of Today.
export type Pulse = Menu['pulse'];
export type MenuGroup = Menu['system'][number];
export type ScreenLink = MenuEntry['screens'][number];

const EMPTY: Menu = { pulse: { asks: 0, running: 0, errors: 0, failed: 0, notes: 0, state: 'calm', line: '', mark: '' }, deck: { title: 'deck', screens: [] }, projects: [], system: [], language: '' };

// entryOf is the entry of a project in the menu, deck's own without one.
export const entryOf = (m: Menu, project?: string) =>
  !project ? m.deck : m.projects.find((x) => x.project === project) ?? (m.master?.project === project ? m.master : undefined);

// MenuContext is the menu the shell read, for the parts of a screen that count what it shows.
export const MenuContext = createContext<Menu>(EMPTY);
export const useMenuData = () => useContext(MenuContext);

// useMenu is the menu of deck, kept fresh.
export const useMenu = () => useLiveRead<Menu>('deck.menu_get', {}, EMPTY);

// Place is a screen to open, of a project or of deck.
export type Place = ScreenLink & { project?: string };

// placesOf are the module's own screens, its files and settings left to its menu; deck's are Today and its own screens.
export function placesOf(m: Menu, project?: string): Place[] {
  if (!project) {
    const own = m.system.flatMap((g) => g.links).filter((l) => !l.project);
    return [{ name: 'cockpit', title: i18n.t('Today'), icon: 'sun' }, ...own];
  }
  const e = entryOf(m, project);
  return e ? e.screens.map((l) => ({ ...l, project })) : [];
}
