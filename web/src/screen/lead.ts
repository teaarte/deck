import { createContext, type ReactNode } from 'react';

// ScreenLead is what the frame puts under a screen's title (a module's state); place is the frame tab's title, not
// repeated; untitled drops the title; slot is the row of tabs, where a phone shows the side panel's button.
export const ScreenLead = createContext<{
  under?: ReactNode; place?: string; untitled?: boolean; slot?: HTMLElement | null;
  // quiet keeps the buttons of blocks' heads light while a card over the screen holds its one accent.
  quiet?: boolean;
}>({});
