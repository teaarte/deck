import type { RefObject } from 'react';
import { call, errorText } from '../../lib/api';
import catalogSchema from '../../lib/catalogSchema';
import { liveRead } from '../../lib/live';
import type { ProcessGet } from '../../lib/frame.gen';
import { createStore, useStore } from '../../lib/store';
import type { Ask } from '../AskCard';

// pressed are the asks the runs of the owner's presses made, which the island opens by itself. spec: SCR-041
const pressed = createStore<number[]>([]);

// RunEnd is what the run of a press came to, as deck.process_asks_list gives it: the calls it waits to make, where it stands
// and why it failed.
export type RunEnd = RunState & { asks: Ask[] };

const runs = new Map<number, Promise<RunEnd | undefined>>();

// watchRun asks deck once what the run of a press came to, and puts the calls it waits to make where the owner pressed.
export function watchRun(process: number): Promise<RunEnd | undefined> {
  let got = runs.get(process);
  if (!got) {
    got = call<RunEnd>('deck.process_asks_list', { process }).then((end) => {
      const fresh = (end?.asks ?? []).map((a) => a.id).filter((id) => !pressed.get().includes(id));
      if (fresh.length) pressed.set([...pressed.get(), ...fresh]);
      return end;
    }, () => undefined);
    runs.set(process, got);
    void got.then(() => setTimeout(() => runs.delete(process), 60000));
  }
  return got;
}

// FINAL are the states a run ends in.
export const FINAL: string[] = catalogSchema.final_states;

// RunState is where a run stands, as deck.process_get gives it.
export type RunState = Pick<ProcessGet, 'state' | 'result' | 'error'>;

// followRun follows a run its press left going until it ends, read live; it stops within 10 s once alive is not.
export function followRun(process: number, onState: (p: RunState) => void, alive: RefObject<boolean>): Promise<void> {
  return new Promise<void>((finished) => {
    let over = false;
    let stop = () => undefined as void;
    const gone = setInterval(() => { if (!alive.current) end(); }, 10000);
    const end = () => {
      if (over) return;
      over = true;
      clearInterval(gone);
      stop();
      finished();
    };
    stop = liveRead<RunState>('deck.process_get', { process }, (p) => {
      if (over || !alive.current) return end();
      onState(p);
      if (FINAL.includes(p.state)) end();
    }, end);
  });
}

// taken says the island opened the asks of presses it holds.
export const taken = (ids: number[]) => pressed.set(pressed.get().filter((id) => !ids.includes(id)));

export const usePressed = () => useStore(pressed);

// LATER are the times Later sets an ask aside until, the last the one it takes when the owner picks none.
export const LATER = ['hour', 'evening', 'morning'] as const;

// askLater sets an ask aside on the server until a time of LATER, on every device; it answers why it failed.
export async function askLater(ask: number, until: (typeof LATER)[number]): Promise<string> {
  try {
    await call('deck.ask_later', { ask, until });
    return '';
  } catch (e) {
    return errorText(e);
  }
}
