import { createContext, type ReactNode } from 'react';
import { createStore } from '../lib/store';

// ScreenLead is what the frame puts under a screen's title (a module's state); place is the frame tab's title, not
// repeated; untitled drops the title.
export const ScreenLead = createContext<{
  under?: ReactNode; place?: string; untitled?: boolean;
  // quiet keeps the buttons of blocks' heads light while a card over the screen holds its one accent.
  quiet?: boolean;
}>({});

// sideSlot is the end of the row of tabs, where a phone shows the side panel's button; a store, so the frame does not
// draw again when the row comes or goes.
export const sideSlot = createStore<HTMLElement | null>(null);
