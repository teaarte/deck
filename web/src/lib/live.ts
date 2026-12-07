import { invoke } from './api';
import { events } from './events';

// liveRead reads a command now, again 400 ms after a change of a topic it named (or topicsOf its answer) and on return
// to the page, one read at a time; a new answer goes to onData, a failed read to onError. It returns its stop.
export function liveRead<T>(command: string, input: Record<string, unknown>, onData: (data: T) => void,
  onError?: (e: unknown) => void, topicsOf?: (data: T) => string[] | undefined): () => void {
  let topics: string[] = [];
  // early are the topics that changed before the first answer named its own.
  let early: string[] | undefined = [];
  let said = '';
  let stopped = false;
  let timer: ReturnType<typeof setTimeout> | undefined;
  // reading is set while a read goes; again says one more goes after it.
  let reading = false;
  let again = false;
  const later = () => {
    if (!timer) timer = setTimeout(() => { timer = undefined; read(); }, 400);
  };
  const read = () => {
    if (reading) {
      again = true;
      return;
    }
    reading = true;
    invoke<T>(command, input).finally(() => {
      reading = false;
      if (again && !stopped) {
        again = false;
        read();
      }
    }).then((a) => {
      topics = a.topics.length ? a.topics : topicsOf?.(a.data) ?? [];
      if (early?.some((t) => topics.includes(t))) later();
      early = undefined;
      const now = JSON.stringify(a.data);
      if (stopped || now === said) return;
      said = now;
      onData(a.data);
    }, (e) => { if (!stopped) onError?.(e); });
  };
  const off = events((e) => {
    if (early) early.push(e.topic);
    else if (topics.includes(e.topic)) later();
  }, read);
  read();
  return () => { stopped = true; clearTimeout(timer); off(); };
}
