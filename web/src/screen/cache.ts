import type { Screen } from '../lib/protocol.gen';

// KEPT is how many screens the tab remembers.
const KEPT = 30;

// kept are the screens read in this tab by address and language, the last read first, each as one screen message of
// what it shows now: a screen opened again shows it at once while it is read again.
const kept = new Map<string, Screen>();

// remembered is the screen read before, none for one not read yet.
export function remembered(key: string): Screen | undefined {
  const s = kept.get(key);
  if (s) {
    kept.delete(key);
    kept.set(key, s);
  }
  return s;
}

// remember keeps what a screen shows after a read.
export function remember(key: string, s: Screen) {
  kept.delete(key);
  kept.set(key, s);
  while (kept.size > KEPT) kept.delete(kept.keys().next().value!);
}
