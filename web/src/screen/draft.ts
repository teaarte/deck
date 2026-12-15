import { createContext } from 'react';

// DraftAt is the address of the open dialog a form sits in, its screen, name and params; none outside a dialog.
export const DraftAt = createContext<string | undefined>(undefined);

// drafts are what the owner typed in a dialog's form and did not send, by dialog and command; the tab's memory alone
// holds them, so a reload starts with none. spec: SCR-044, DSCR-039
const drafts = new Map<string, Record<string, unknown>>();

export const draftOf = (key: string | undefined) => (key ? drafts.get(key) : undefined);

// keepDraft stores the fields typed, or drops the draft when none is.
export function keepDraft(key: string, values: Record<string, unknown>) {
  if (Object.keys(values).length) drafts.set(key, values);
  else drafts.delete(key);
}

export const dropDraft = (key: string) => { drafts.delete(key); };
