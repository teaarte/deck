import { useContext } from 'react';
import { newKey, Refusal } from '../lib/api';
import type { Action } from '../lib/catalog.gen';
import { errorText } from '../lib/notify';
import { holdPress, offerUndo } from '../ui/actions/undo';
import { act } from './act';
import { Port, type BlockPort, type Reply } from './port';

export type { Reply } from './port';

// useBlockContext is the port of the block a button is drawn in; its presses go through its screen.
export const useBlockContext = () => useContext(Port);

// press sends a button with what the owner gave it and the key of the press through the port of its block and gives
// the reply; a button outside a screen acts by itself. One that holds waits while the owner may take it back.
export async function press(port: BlockPort | undefined, a: Action, input?: Record<string, unknown>, key = newKey()): Promise<Reply> {
  if (a.hold && !(await holdPress(a.label ?? ''))) return { taken: true };
  if (port) return port.press(a, input, key);
  return run(input ? { ...a, params: { ...a.params, ...input } } : a, key);
}

// run acts on a pressed button with the key of its press and offers its undo once it went through; a failed call is its
// error.
export async function run(a: Action, key?: string): Promise<Reply> {
  try {
    const done = await act(a, key);
    if (a.undo) offerUndo(a.undo, a.label ?? '');
    return done;
  } catch (e) {
    // A proxy in front of deck that lost it answers 502 to 504: no answer of deck came.
    const lost = !(e instanceof Refusal) || e.status >= 502 && e.status <= 504;
    return { error: errorText(e), gone: e instanceof Refusal && e.status === 410, lost };
  }
}
