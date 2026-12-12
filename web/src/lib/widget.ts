import { useEffect, useRef, useSyncExternalStore } from 'react';
import { useTranslation } from 'react-i18next';
import { liveRead } from './live';
import type { Action, Data } from './catalog.gen';
import type { Message, Node } from './protocol.gen';
import { Store } from '../protocol/store';
import { onDevice } from '../screen/cache';

// widgetTopics are the topics the root of a widget names, after which it is read again.
const widgetTopics = (m: Message) => ('root' in m ? (m.nodes[m.root]?.props as { topics?: string[] } | undefined)?.topics : undefined);

// kept is the last read of each widget a reader keeps on the device, so a card drawn again stands at once.
const kept = onDevice<Message>('widgets');

// Seen is what a widget's readers draw from: whether it was read, why its read failed, its root's data and node.
interface Seen { read: boolean; error: string; data?: Data; node?: Node }

// put gives the store a widget read; one of another version of the protocol is not drawn, the reader keeps its own.
function put(store: Store, m: Message) {
  try {
    store.apply([m], store.ticket());
  } catch {
    // The reader stands without it.
  }
}

// merged is a read of changes with the root's values it did not give taken from the store, so the store holds them all.
function merged(store: Store, m: Message): Message {
  if (!('root' in m) || !store.root) return m;
  const was = (store.data[store.root] as { value?: object } | undefined)?.value;
  const now = m.data[m.root] as (Data & { value?: object }) | undefined;
  return now ? { ...m, data: { ...m.data, [m.root]: { ...now, value: { ...was, ...now.value } } } } : m;
}

// Reading is one read of deck.widget_get into a store, shared by every reader of the same input.
class Reading {
  store = new Store();
  seen: Seen = { read: false, error: '' };
  users = 0;
  stop = () => undefined as void;
  private heard = new Set<() => void>();

  constructor(private input: Record<string, unknown>, private partial: boolean, private late: boolean, private keep?: string) {
    const m = keep ? kept.get(keep) : undefined;
    if (m) put(this.store, m);
    this.store.listen(() => this.tell({}));
    this.tell({ read: !!m });
  }

  listen = (f: () => void) => {
    this.heard.add(f);
    return () => { this.heard.delete(f); };
  };

  private tell(s: Partial<Seen>) {
    const root = this.store.root ?? '';
    this.seen = { ...this.seen, ...s, data: this.store.data[root], node: this.store.nodes[root] };
    for (const f of this.heard) f();
  }

  start = () => {
    this.stop();
    this.stop = liveRead<Message>('deck.widget_get', this.input, (m) => {
      const all = this.partial ? merged(this.store, m) : m;
      if (this.keep) kept.set(this.keep, all);
      put(this.store, all);
      this.tell({ read: true, error: '' });
    }, (e) => this.tell({ error: (e as Error).message }), widgetTopics, this.partial, this.late);
  };
}

const reads = new Map<string, Reading>();
const NONE: Action[] = [];
const EMPTY = {};

// Widget is a widget as its readers see it: its store, its root's values by the name of its out, its buttons, whether
// a value is shown, why its read failed and the press that reads it again.
export interface Widget<T> { store: Store; value: Partial<T>; actions: Action[]; read: boolean; error: string; retry: () => void }

// useWidget reads a widget into a store fresh by its topics, in the owner's language, one read for all its readers;
// partial reads changes only, keep names its last read kept on the device, off reads nothing and keeps what it showed.
export function useWidget<T>(input: Record<string, unknown>, o: { partial?: boolean; late?: boolean; keep?: string; off?: boolean } = {}): Widget<T> {
  const lang = useTranslation().i18n.language;
  const key = [lang, JSON.stringify(input), !!o.partial, !!o.late].join(' ');
  let r = reads.get(key);
  if (!r) {
    r = new Reading(input, !!o.partial, !!o.late, o.keep && lang + ' ' + o.keep);
    reads.set(key, r);
  }
  const it = r;
  useEffect(() => {
    // A reading made for a reader that is off goes once no reader uses it.
    if (o.off) return () => { if (!it.users && reads.get(key) === it) reads.delete(key); };
    reads.set(key, it);
    if (it.users++ === 0) it.start();
    return () => {
      if (--it.users > 0) return;
      it.stop();
      reads.delete(key);
    };
  }, [it, key, o.off]);
  const seen = useSyncExternalStore(it.listen, () => it.seen);
  // A reader shows what it showed last, its store too, until its new read answers.
  const shown = useRef<{ seen: Seen; store: Store }>(undefined);
  if (seen.read) shown.current = { seen, store: it.store };
  const { seen: at, store } = seen.read ? shown.current! : shown.current ?? { seen, store: it.store };
  return {
    store,
    value: (at.data as { value?: Partial<T> } | undefined)?.value ?? EMPTY,
    actions: at.node?.widget?.actions ?? NONE,
    read: at.read,
    error: seen.error,
    retry: it.start,
  };
}
