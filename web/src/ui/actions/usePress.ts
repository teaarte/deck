import { createContext, useContext, useRef, useState } from 'react';
import type { Action } from '../../lib/catalog.gen';
import { Kept } from '../../lib/api';
import { press, useBlockContext, type Reply } from '../../screen/press';
import i18n from '../../lib/i18n';
import { outcome } from '../../screen/act';
import { watchRun } from './pressStore';

// Holding is what a press that holds tells the part of the screen it was made in: its call went through.
export const Holding = createContext<(() => void) | undefined>(undefined);

// failure is why the run a press started failed, while the button stays busy; the calls it waits to make come up by
// themselves, and a run that ends well or goes on tells nothing here.
async function failure(done: Reply): Promise<string> {
  const started = outcome(done).started;
  if (!started) return '';
  const end = await watchRun(started);
  if (!end || end.asks.length || end.state !== 'error') return '';
  return end.error || i18n.t('the run failed');
}

// usePress presses a button once at a time with what the owner gave it; busy is while its press and the run it started
// go, error why the reply or the run says it failed. A press that holds steps its part of the screen aside once it went.
export function usePress(act: Action) {
  const ctx = useBlockContext();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const running = useRef(false);
  // key is the key of the press until it gets an answer, so a press again after a lost one is the same call.
  const key = useRef(new Kept());
  const holding = useContext(Holding);
  const label = act.label ?? '';
  const send = async (input?: Record<string, unknown>): Promise<Reply | undefined> => {
    if (running.current) return undefined;
    running.current = true;
    setBusy(true);
    setError('');
    try {
      const r = await press(ctx, act, input, key.current.for(input));
      key.current.answered(r.lost);
      // A press on what is over already tells nothing: its screen reads anew.
      const failed = r.gone ? '' : r.error || (await failure(r));
      setError(failed);
      if (act.hold && !failed) holding?.();
      return r;
    } finally {
      running.current = false;
      setBusy(false);
    }
  };
  return { busy, label, send, error, clear: () => setError('') };
}
