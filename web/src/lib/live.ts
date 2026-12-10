import { invoke } from './api';
import { events } from './events';

// liveRead reads a command now, 400 ms after a change of a topic it named (or topicsOf its answer) and on a resume, one
// at a time, to onData or onError; partial names the changes as topic, late goes after the frame's. It returns its stop.
export function liveRead<T>(command: string, input: Record<string, unknown>, onData: (data: T) => void,
  onError?: (e: unknown) => void, topicsOf?: (data: T) => string[] | undefined, partial = false, late = false): () => void {
  let topics: string[] = [];
  // changed are the topics heard since the last read; none for a whole read.
  let changed = new Set<string>();
  let whole = true;
  // early are the topics that changed before the first answer named its own.
  let early: string[] | undefined = [];
  let said = '';
  let stopped = false;
  let timer: ReturnType<typeof setTimeout> | undefined;
  // reading is set while a read goes; again says one more goes after it.
  let reading = false;
  let again = false;
  const later = () => {
    if (!timer) timer = setTimeout(() => { timer = undefined; read(false); }, 400);
  };
  const read = (all = true) => {
    whole ||= all;
    if (reading) {
      again = true;
      return;
    }
    reading = true;
    const some = partial && !whole && changed.size > 0 ? { topic: [...changed].join(' ') } : {};
    changed = new Set();
    whole = false;
    invoke<T>(command, { ...input, ...some }).finally(() => {
      reading = false;
      if (again && !stopped) {
        again = false;
        read(false);
      }
    }).then((a) => {
      topics = a.topics.length ? a.topics : topicsOf?.(a.data) ?? [];
      if (early?.some((t) => topics.includes(t))) {
        early.filter((t) => topics.includes(t)).forEach((t) => changed.add(t));
        later();
      }
      early = undefined;
      const now = JSON.stringify(a.data);
      if (stopped || now === said) return;
      said = now;
      onData(a.data);
    }, (e) => { if (!stopped) onError?.(e); });
  };
  const off = events((e) => {
    if (early) early.push(e.topic);
    else if (topics.includes(e.topic)) {
      changed.add(e.topic);
      later();
    }
  }, () => read(), late);
  read();
  return () => { stopped = true; clearTimeout(timer); off(); };
}
