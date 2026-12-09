import { createContext, type ReactNode } from 'react';

// ScreenLead is what the frame puts under a screen's title (a module's state); place is the title of the frame's tab,
// not repeated; untitled drops the title; slot is the row of tabs, where a phone shows the side panel's button.
export const ScreenLead = createContext<{ under?: ReactNode; place?: string; untitled?: boolean; slot?: HTMLElement | null }>({});
