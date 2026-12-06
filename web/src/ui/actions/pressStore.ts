import type { RefObject } from 'react';
import { call } from '../../lib/api';
import catalogSchema from '../../lib/catalogSchema';
import { liveRead } from '../../lib/live';
import type { Action } from '../../lib/catalog.gen';
import type { AsksList, ProcessGet } from '../../lib/frame.gen';
import { createStore, useStore } from '../../lib/store';

// PressAsk is a call a run started by a button waits to make, as deck.process_asks_list gives it.
export interface PressAsk {
  id: number; what: string; where: string; who: string; command?: string; payload?: unknown; allow: Action; deny: Action;
  // change is what a yes allows in deck's words, waits why it waits, actions every answer the server offers: always among them.
  change?: string; waits?: string; actions?: Action[];
  // headline is the module the call changes and what changes, why the caller's words, read the whole mark, diff the change.
  headline?: string; why?: string; read?: string; diff?: string; folded?: boolean;
}

const asks = createStore<PressAsk[]>([]);

// RunEnd is what the run of a press came to, as deck.process_asks_list gives it: the calls it waits to make, where it stands
// and why it failed.
export type RunEnd = RunState & { asks: PressAsk[] };

const runs = new Map<number, Promise<RunEnd | undefined>>();

// watchRun asks deck once what the run of a press came to, and puts the calls it waits to make where the owner pressed.
export function watchRun(process: number): Promise<RunEnd | undefined> {
  let got = runs.get(process);
  if (!got) {
    got = call<RunEnd>('deck.process_asks_list', { process }).then((end) => {
      const fresh = (end?.asks ?? []).filter((a) => !asks.get().some((x) => x.id === a.id));
      if (fresh.length) asks.set([...asks.get(), ...fresh]);
      return end;
    }, () => undefined);
    runs.set(process, got);
    void got.then(() => setTimeout(() => runs.delete(process), 60000));
  }
  return got;
}

// keep leaves the cards of the asks still open, taking off those deck closed by itself: done already, or out of date.
const keep = (open: Open | null) => {
  const ids = new Set((open ?? []).map((a) => a.id));
  asks.set(asks.get().filter((a) => ids.has(a.id)));
};

// FINAL are the states a run ends in.
export const FINAL: string[] = catalogSchema.final_states;

// RunState is where a run stands, as deck.process_get gives it.
export type RunState = Pick<ProcessGet, 'state' | 'result' | 'error'>;
// Open is what the window reads of the asks still open.
type Open = Pick<AsksList[number], 'id'>[];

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

// settleAsks takes off the cards of asks deck closed by itself meanwhile.
export function settleAsks() {
  if (asks.get().length) call<Open>('deck.asks_list', { fields: ['id'] }).then(keep, () => undefined);
}

// followAsks keeps the cards to the asks still open while they are shown; it returns its stop.
export const followAsks = () => liveRead<Open>('deck.asks_list', { fields: ['id'] }, keep);

// dropAsk takes an ask off the window once answered or left for the cockpit.
export const dropAsk = (id: number) => asks.set(asks.get().filter((a) => a.id !== id));

export const usePressAsks = () => useStore(asks);
