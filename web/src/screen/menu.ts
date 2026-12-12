import { createStore, useStore } from '../lib/store';
import { EMPTY, type Menu } from '../hooks/useMenu';

// shown is the menu the shell read, for the parts of a screen that count what it shows.
const shown = createStore<Menu>(EMPTY);

// setMenu puts the menu the shell read in place of the last one; a part that did not change stays the same object,
// so who reads only that part is not drawn again.
export function setMenu(m: Menu) {
  const was = shown.get() as unknown as Record<string, unknown>;
  shown.set(Object.fromEntries(Object.entries(m).map(([k, v]) => [k, JSON.stringify(v) === JSON.stringify(was[k]) ? was[k] : v])) as Menu);
}

// useMenuOf is a part of the menu, drawn again only when select gives another value.
export const useMenuOf = <S>(select: (m: Menu) => S): S => useStore(shown, select);

// useMenuData is the whole menu, drawn again on every change of it.
export const useMenuData = (): Menu => useStore(shown);
