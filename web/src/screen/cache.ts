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

// DEVICE prefixes the reads kept on this device between loads.
const DEVICE = 'deck-kept-';
const onDeviceNames = new Set<string>();

// onDevice is a map kept in this device's storage under name: a load draws what the last one showed before its reads
// answer. A private window keeps none.
export function onDevice<T>(name: string): Map<string, T> {
  const key = DEVICE + name;
  onDeviceNames.add(key);
  let m: Map<string, T>;
  try {
    m = new Map(JSON.parse(localStorage.getItem(key) ?? '[]') as [string, T][]);
  } catch {
    m = new Map();
  }
  let timer: ReturnType<typeof setTimeout> | undefined;
  const set = m.set.bind(m);
  m.set = (k: string, v: T) => {
    set(k, v);
    timer ??= setTimeout(() => {
      timer = undefined;
      try { localStorage.setItem(key, JSON.stringify([...m])); } catch { /* full or private: the next load reads anew */ }
    }, 500);
    return m;
  };
  return m;
}

// forgetDevice drops the reads kept on this device, as a page signed out shows nothing of deck.
export function forgetDevice() {
  for (const key of onDeviceNames) localStorage.removeItem(key);
}
