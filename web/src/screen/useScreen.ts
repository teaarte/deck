import { startTransition, useEffect, useRef, useState } from 'react';
import { call } from '../lib/api';
import { events, type LiveEvent } from '../lib/events';
import i18n from '../lib/i18n';
import { useTranslation } from 'react-i18next';
import { errorText } from '../lib/api';
import catalogSchema from '../lib/catalogSchema';
import type { Action } from '../lib/catalog.gen';
import { setParam, type Route } from '../app/router';
import { pickParams, placeKey, serverParams, wholeKey } from './place';
import type { Message, ReadState, Screen } from '../lib/protocol.gen';
import { Store, VERSION } from '../protocol/store';
import { remember, remembered } from './cache';
import type { Read, ScreenHost } from './port';
import { run } from './press';

const TOPICS: string[] = catalogSchema.topics;
// SLOW is how long a first read of a screen may take before the screen says deck is slow; QUICK how long after a
// press the changes it made are read at once.
const SLOW = 12_000;
const QUICK = 3_000;

type Props = Record<string, unknown> | undefined;

// rootTopics are the topics the root of a screen names, after which it is read again.
const rootTopics = (store: Store): string[] | undefined => (store.nodes[store.root ?? '']?.props as Props)?.topics as string[] | undefined;

// shownOf is what a store shows as one screen message, none before a whole read.
const shownOf = (store: Store): Screen | undefined => store.root === undefined ? undefined
  : { version: VERSION, root: store.root, nodes: store.nodes, data: Object.fromEntries(Object.entries(store.data).filter(([, d]) => d !== undefined)) as Screen['data'] };

// keyOf is the key of a screen in the tab's cache: its address as read whole, in the language shown.
const keyOf = (r: Route) => wholeKey(r) + ' ' + i18n.language;

// inputOf is the read of a screen at the address r, with what the owner opened as its state; a screen as it opens
// has nothing opened.
function inputOf(r: Route, opened: ReadState = {}, extra: Record<string, unknown> = {}) {
  const params = serverParams(r);
  const state: ReadState = {
    ...(r.params?.dialog ? { dialog: r.params.dialog } : {}),
    ...(r.params?.tab ? { tab: r.params.tab } : {}),
    ...(r.params?.sub ? { sub: r.params.sub } : {}),
    ...opened,
  };
  return { project: r.project, screen: r.screen, record: r.record, ...(params ? { params: JSON.stringify(params) } : {}),
    ...(Object.keys(state).length ? { state } : {}), ...extra };
}

// Early is a first read begun before its screen is drawn, with the changes deck told meanwhile.
type Early = { input: string; read: Promise<Message[]>; heard: LiveEvent[]; stop: () => void };

// early are the first reads of screens begun before the screen is drawn, by their key; the screen takes its own.
const early = new Map<string, Early>();

// readEarly begins the first read of a screen about to open, which the screen takes once it mounts.
export function readEarly(r: Route) {
  const key = keyOf(r);
  const input = inputOf(r);
  const read = call<Message[]>('deck.screen_get', input);
  read.catch(() => undefined);
  const heard: LiveEvent[] = [];
  early.get(key)?.stop();
  const begun: Early = { input: JSON.stringify(input), read, heard, stop: events((e) => heard.push(e)) };
  early.set(key, begun);
  setTimeout(() => {
    if (early.get(key) !== begun) return;
    early.delete(key);
    begun.stop();
  }, 10_000);
}

// useScreen reads a screen and keeps it fresh by its topics, read again once shown when hidden; its host acts on a press
// and reads a filter's block, a page, a dialog or a tab; stale is why a later read failed, until one goes through.
export function useScreen(route: Route, shownNow = true) {
  const [drawn, setDrawn] = useState<{ store: Store; key: string; host: ScreenHost }>();
  const [error, setError] = useState('');
  const [slow, setSlow] = useState(false);
  const [stale, setStale] = useState('');
  const routeRef = useRef(route);
  routeRef.current = route;
  const lang = useTranslation().i18n.language;
  const shownRef = useRef(shownNow);
  shownRef.current = shownNow;
  // missedHidden is set by a change heard while the screen was not shown; again reads it whole.
  const missedHidden = useRef(false);
  const again = useRef<() => void>(() => undefined);
  // after are the blocks a pick at the top reads again once it is in the address; readAfter reads them.
  const after = useRef<string[]>(undefined);
  const readAfter = useRef<(ids: string[]) => void>(() => undefined);
  const retry = useRef<() => void>(() => undefined);
  // A pick of a filter reads the screen again into the same store; another key draws another screen. A screen whose
  // picks became known after its first read keeps its key.
  const place = useRef<{ key: string; route: Route }>(undefined);
  const key = place.current && placeKey(place.current.route) === placeKey(route) ? place.current.key : placeKey(route);
  place.current = { key, route };
  const whole = wholeKey(route);
  // folds are the collapsed blocks the owner opened, by the key of the screen, read with it from then on.
  const folds = useRef(new Map<string, Set<string>>());

  useEffect(() => {
    let gone = false;
    const picked: Record<string, Record<string, string>> = {};
    const pages: Record<string, number> = {};
    const opened = folds.current.get(key) ?? new Set<string>();
    folds.current.set(key, opened);
    // input is a read of the screen with what the owner has opened as its state; more is the state of a block read.
    const input = (extra: Record<string, unknown> = {}, more: ReadState = {}) => inputOf(routeRef.current, {
      ...(Object.keys(picked).length ? { filters: picked } : {}),
      ...(Object.keys(pages).length ? { pages } : {}),
      ...(opened.size ? { open: [...opened] } : {}),
      ...more,
    }, extra);
    const store = new Store();
    let generation = 0;
    // wide is the ticket of the last read of the whole screen or of a topic, which leaves the tabs not shown as they were.
    let wide = 0;
    // topics are those the screen named once read; until then any topic of the catalog.
    let topics: string[] | undefined;
    // shown is set once the screen is drawn; a failed read then leaves it drawn.
    let shown = false;
    const read = (block: string, kind: Read, c: Record<string, unknown> = {}) => {
      switch (kind) {
        case 'filter': {
          const f = { ...picked[block], [String(c.field)]: String(c.value ?? '') };
          if (!c.value) delete f[String(c.field)];
          if (Object.keys(f).length) picked[block] = f;
          else delete picked[block];
          return void readBlock(block);
        }
        case 'more':
          pages[block] = (pages[block] ?? 1) + 1;
          return void readBlock(block);
        case 'unfold':
          if (opened.has(block)) return;
          opened.add(block);
          return void readBlock(block);
        case 'dialog':
          return void readBlock(block, { dialog: String(c.dialog ?? '') });
        case 'pick': {
          // The blocks after the filter in its place and those of the side are read again with the pick, once it is
          // in the address.
          const param = String(c.param), value = String(c.value ?? '');
          if (routeRef.current.params?.[param] === value) return;
          const place = Object.values(store.nodes).find((n) => n.children?.includes(block));
          const ids = place?.children ?? [];
          const side = (store.root ? (store.nodes[store.root]?.props as { side?: string[] } | undefined)?.side : undefined) ?? [];
          const next = [...ids.slice(ids.indexOf(block) + 1), ...side.filter((id) => !ids.includes(id))];
          after.current = next.filter((id) => id !== block && store.nodes[id]?.kind !== 'filter');
          return setParam(param, value);
        }
        case 'tab': {
          // A tab shown with what the last wide read gave it is not read again.
          const ids = (c.children as string[] | undefined) ?? [];
          if (wide > 0 && ids.length > 0 && ids.every((id) => store.since(id) >= wide)) return;
          return void readBlock(block, { [String(c.param) as 'tab' | 'sub']: String(c.key ?? '') });
        }
      }
    };
    const press = async (a: Action, key: string) => {
      const r = await run(a, key);
      // What the press changed is read as soon as deck tells it; a press on what was over already reads it all anew.
      if (r.gone) void load();
      else if (!r.error) {
        quick = Date.now() + QUICK;
        flush();
      }
      return r;
    };
    const host: ScreenHost = { press, read };
    const kept = () => keyOf(routeRef.current);
    // apply gives the store a read and keeps what it shows; a read of another version is the screen's error.
    const apply = (msgs: Message[], ticket: number) => {
      try {
        store.apply(msgs, ticket);
      } catch (e) {
        setError((e as Error).message);
        return false;
      }
      topics = rootTopics(store) ?? topics;
      const now = shownOf(store);
      if (now) remember(kept(), now);
      return true;
    };
    // draw gives the store a whole read; the first draws the screen.
    const draw = (msgs: Message[], ticket: number) => {
      if (!apply(msgs, ticket)) return;
      pickParams(routeRef.current, Object.values(store.nodes).filter((n) => n.kind === 'filter').map((n) => String((n.props as Props)?.param)));
      if (!shown && store.root !== undefined) {
        shown = true;
        setDrawn({ store, key, host });
      }
    };
    const load = async () => {
      const mine = ++generation;
      const ticket = store.ticket();
      // A first read that takes long says so, rather than a skeleton without end.
      const late = setTimeout(() => { if (!gone && !shown && mine === generation) setSlow(true); }, SLOW);
      try {
        const asked = input();
        let begun = early.get(kept());
        if (begun) {
          early.delete(kept());
          begun.stop();
          if (begun.input !== JSON.stringify(asked)) begun = undefined;
        }
        const msgs = await (begun ? begun.read : call<Message[]>('deck.screen_get', asked));
        if (gone || mine !== generation) return;
        setError('');
        setStale('');
        setSlow(false);
        wide = ticket;
        draw(msgs, ticket);
        // A change heard while the screen was first read, before it mounted too, is read again now that it is drawn.
        begun?.heard.forEach(onEvent);
        flush();
      } catch (e) {
        if (gone || mine !== generation) return;
        setSlow(false);
        if (shown) setStale(errorText(e));
        else setError(errorText(e));
      } finally {
        clearTimeout(late);
      }
    };
    // readBlock reads the data of one block and those inside it; a read of a block with a when draws the screen whole.
    const readBlock = async (block: string, more: ReadState = {}) => {
      const mine = generation;
      const ticket = store.ticket();
      try {
        const msgs = await call<Message[]>('deck.screen_get', input({ block }, more));
        if (gone || mine !== generation) return;
        apply(msgs, ticket);
      } catch (e) {
        if (!gone) setStale(errorText(e));
      }
    };
    // pending are the changes heard and not read yet; one read of them goes at a time, and what comes meanwhile goes
    // after it, every topic together. Shortly after a press a change is read at once.
    const pending = new Map<string, LiveEvent>();
    let timer: ReturnType<typeof setTimeout> | undefined;
    let reading = false;
    let quick = 0;
    const flush = () => {
      clearTimeout(timer);
      timer = undefined;
      if (reading || !shown || pending.size === 0) return;
      const es = [...pending.values()];
      pending.clear();
      reading = true;
      // A read that hangs holds the next ones no longer than SLOW; a newer read wins by its ticket anyway.
      let wait: ReturnType<typeof setTimeout> | undefined;
      void Promise.race([reread(es), new Promise((r) => { wait = setTimeout(r, SLOW); })]).finally(() => {
        clearTimeout(wait);
        reading = false;
        flush();
      });
    };
    const reread = async (es: LiveEvent[]) => {
      const mine = generation;
      const ticket = store.ticket();
      const projects = new Set(es.map((x) => x.project ?? ''));
      const changed = projects.size === 1 ? [...projects][0] : '';
      try {
        const msgs = await call<Message[]>('deck.screen_get', input({ topic: [...new Set(es.map((x) => x.topic))].join(' '), ...(changed ? { changed } : {}) }));
        if (gone || mine !== generation) return;
        wide = ticket;
        if (apply(msgs, ticket)) setStale('');
      } catch (e) {
        if (!gone) setStale(errorText(e));
      }
    };
    const onEvent = (e: LiveEvent) => {
      if (!(topics ?? TOPICS).includes(e.topic)) return;
      if (!shownRef.current) {
        missedHidden.current = true;
        return;
      }
      pending.set(e.topic + ' ' + (e.project ?? ''), e);
      if (reading) return;
      if (Date.now() < quick) flush();
      else if (!timer) timer = setTimeout(flush, 200);
    };
    const stop = events(onEvent, () => void load());
    again.current = () => void load();
    readAfter.current = (ids) => ids.forEach((id) => void readBlock(id));
    retry.current = () => {
      setError('');
      void load();
    };
    setDrawn(undefined);
    setSlow(false);
    setStale('');
    // A screen read before shows as soon as the frame is drawn, apart from it, so a card growing into it starts at
    // once; it is read again.
    const before = remembered(kept());
    if (before) startTransition(() => draw([before], store.ticket()));
    void load();
    return () => {
      gone = true;
      clearTimeout(timer);
      stop();
    };
  }, [key]);

  useEffect(() => {
    if (shownNow && missedHidden.current) {
      missedHidden.current = false;
      again.current();
    }
  }, [shownNow]);
  const picked = useRef({ key, whole });
  useEffect(() => {
    const was = picked.current;
    picked.current = { key, whole };
    if (was.key !== key || was.whole === whole) return;
    const ids = after.current;
    after.current = undefined;
    if (ids) readAfter.current(ids);
    else again.current();
  }, [key, whole]);
  // Another language reads the screen again into the same store, so what is open and typed stays.
  const first = useRef(true);
  useEffect(() => {
    if (first.current) first.current = false;
    else if (shownRef.current) again.current();
    else missedHidden.current = true;
  }, [lang]);

  // A store of the screen before is not drawn again under the key of the next one.
  const shown = drawn?.key === key ? drawn : undefined;
  return { store: shown?.store, host: shown?.host, error, stale, slow, retry: () => retry.current(), key };
}
