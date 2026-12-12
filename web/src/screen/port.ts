import { createContext, useContext, useMemo } from 'react';
import type { Effect } from '../lib/api';
import type { Action } from '../lib/catalog.gen';

// Reply is what a screen says of a press: why the call failed, or its answer; gone, that what it acted on was over
// already, so a button tells nothing; lost, that no answer came, so a press again keeps its key.
export interface Reply { error?: string; result?: unknown; effect?: Effect; gone?: boolean; lost?: boolean }

// Read is why a block asks the screen for its data again: a filter picked, the next page, a dialog opened, a tab
// shown, a collapsed block opened, or a pick at the top the blocks after it read.
export type Read = 'filter' | 'more' | 'dialog' | 'tab' | 'unfold' | 'pick';

// PortRead adds the chat's in, a topic picked, which only the chat widget's own port answers; a screen drops it.
export type PortRead = Read | 'in';

// BlockPort is all a block does through its screen: press a button with the key of the press, read its data again.
export interface BlockPort {
  press(action: Action, input: Record<string, unknown> | undefined, key: string): Promise<Reply>;
  read(kind: PortRead, context?: Record<string, unknown>): void;
}

// ScreenHost is what a drawn screen does for its blocks: act on a press and answer it, read a block by its id.
export interface ScreenHost {
  press(action: Action, key: string): Promise<Reply>;
  read(block: string, kind: Read, context?: Record<string, unknown>): void;
}

// Host is the host of the screen drawn around; none outside a screen.
export const Host = createContext<ScreenHost | undefined>(undefined);

// Port is the port of the block drawn around.
export const Port = createContext<BlockPort | undefined>(undefined);

// usePort is the port of the block of id on the screen drawn around.
export function usePort(id: string): BlockPort | undefined {
  const host = useContext(Host);
  return useMemo(() => host && {
    press: (a, input, key) => host.press(input ? { ...a, params: { ...a.params, ...input } } : a, key),
    read: (kind, context = {}) => { if (kind !== 'in') host.read(id, kind, context); },
  }, [host, id]);
}
