import { createContext, useContext, useEffect, useRef, useState } from 'react';
import type { Action } from '../../lib/catalog.gen';
import { Kept } from '../../lib/api';
import { press, useBlockContext, type Reply } from '../../screen/press';
import i18n from '../../lib/i18n';
import { lineOf, outcome } from '../../screen/act';
import { tell, watchRun } from './pressStore';

// SAID is how long the line a run answered stays at its button.
const SAID = 2500;

// Holding is what a press that holds tells the part of the screen it was made in: its call went through.
export const Holding = createContext<(() => void) | undefined>(undefined);

// ended is how the run a press started ended, while the button stays busy: why it failed, or its result's line once
// done; a call that ran no process tells the line it answered on the island, as its button may be gone.
async function ended(done: Reply): Promise<{ failed: string; said: string }> {
  const started = outcome(done).started;
  if (!started) {
    const line = (done.result as { line?: unknown } | undefined)?.line;
    if (typeof line === 'string' && line.trim()) tell(lineOf(line));
    return { failed: '', said: '' };
  }
  const end = await watchRun(started);
  if (!end || end.asks.length) return { failed: '', said: '' };
  if (end.state === 'error') return { failed: end.error || i18n.t('the run failed'), said: '' };
  return { failed: '', said: end.state === 'done' ? lineOf(end.result) : '' };
}

// usePress presses a button once at a time: busy while its press and run go, error why either failed, said its run's
// line for SAID ms. A press that holds steps its part aside once it went; went hears the call's answer before its run.
export function usePress(act: Action, went?: (r: Reply) => void) {
  const ctx = useBlockContext();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [said, setSaid] = useState('');
  const running = useRef(false);
  useEffect(() => {
    if (!said) return;
    const t = setTimeout(() => setSaid(''), SAID);
    return () => clearTimeout(t);
  }, [said]);
  // key is the key of the press until it gets an answer, so a press again after a lost one is the same call.
  const key = useRef(new Kept());
  const holding = useContext(Holding);
  const label = act.label ?? '';
  const send = async (input?: Record<string, unknown>): Promise<Reply | undefined> => {
    if (running.current) return undefined;
    running.current = true;
    setBusy(true);
    setError('');
    setSaid('');
    try {
      const r = await press(ctx, act, input, key.current.for(input));
      key.current.answered(r.lost);
      if (!r.error && !r.gone) went?.(r);
      // A press on what is over already tells nothing: its screen reads anew.
      const end = r.gone ? { failed: '', said: '' } : r.error ? { failed: r.error, said: '' } : await ended(r);
      const failed = end.failed;
      setError(failed);
      setSaid(end.said);
      if (act.hold && !failed) holding?.();
      return r;
    } finally {
      running.current = false;
      setBusy(false);
    }
  };
  return { busy, label, send, error, said, clear: () => { setError(''); setSaid(''); } };
}
