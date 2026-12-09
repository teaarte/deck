import { useEffect, useLayoutEffect, useRef, useState } from 'react';
import { Button, Group, Stack, Text } from '@mantine/core';
import { useTranslation } from 'react-i18next';
import type { Action } from '../lib/catalog.gen';
import { openTopic } from '../chat/chatStore';
import { usePhone } from '../hooks/usePhone';
import { useDeckWidget } from '../lib/widget';
import { run } from '../screen/press';
import { actionIcon } from '../ui/actions/ActionButton';
import { Failed } from '../ui/actions/Failed';
import { AskCard, type Ask } from '../ui/AskCard';
import { NamedIcon } from '../ui/NamedIcon';
import { taken, usePressed } from '../ui/actions/pressStore';
import s from './island.module.css';
import { go, onMove, onToday, parse, still, useRoute } from './router';
import { TodayDate } from './TodayDate';
import { TodayPanel } from './TodayPanel';

// Attention is what the island reads of deck's one attention: its state, the line of that state and how many.
interface Attention { state: 'ask' | 'error' | 'chat' | 'done' | 'working' | 'idle'; line?: string; count: number }

// Line is the first line of Today: what it says and the buttons the server gives it.
interface Line { kind: string; title: string; text?: string; icon?: string; tone?: string; actions?: Action[] }

// Parts are the island widget's values: the attention, the asks oldest first in deck's one shape, those set aside
// marked later, and the line of Today that needs the owner (no agent model, or the first setup). spec: MST-032
interface Parts { attention?: Attention; asks?: (Ask & { topic?: number; later?: boolean })[]; today?: Line[] }

// SAID are the states whose line the calm island says beside the date.
const SAID = new Set(['working', 'done', 'error', 'chat']);

// SHOWN keeps on this device the asks the island grew into, so a move between screens or a reload does not grow it again.
const SHOWN = 'deck.island.shown';

const readShown = (): number[] => {
  try {
    const v: unknown = JSON.parse(localStorage.getItem(SHOWN) ?? '[]');
    return Array.isArray(v) ? v.filter((x): x is number => typeof x === 'number') : [];
  } catch {
    return [];
  }
};

const keepShown = (ids: number[]) => {
  try { localStorage.setItem(SHOWN, JSON.stringify(ids.slice(-200))); } catch { /* a private window keeps none */ }
};

// Island floats at the top centre, a black capsule of deck's attention: a press unfolds Today; a new ask, or one the
// owner's press made, grows it once into a stack of cards; a question opens the chat. spec: SCR-036, DSCR-032
export function Island() {
  const { t } = useTranslation();
  const phone = usePhone();
  const route = useRoute();
  const parts = useDeckWidget<Parts>('island');
  // grown is the stack of asks unfolded; went are the asks answered or set aside until asks_list reads them gone.
  const [grown, setGrown] = useState(false);
  const [went, setWent] = useState<number[]>([]);
  // first are the asks it grew for, those of the owner's presses before the new, shown before the others; pulse counts
  // the new asks, to pulse the count.
  const [first, setFirst] = useState<number[]>([]);
  const [pulse, setPulse] = useState(0);
  const pressed = usePressed();
  const [open, setOpen] = useState(false);
  const layer = useRef<HTMLDivElement>(null);
  const a = parts.attention;
  const state = a?.state ?? 'idle';
  const asks = state === 'ask' ? (parts.asks ?? []).filter((x) => !x.later) : [];
  const words = asks.find((x) => x.topic);
  const calls = asks.filter((x) => !x.topic);
  const ids = calls.map((x) => x.id).join();
  const left = calls.filter((x) => !went.includes(x.id));
  const ask = first.map((id) => left.find((x) => x.id === id)).find((x) => !!x) ?? left[0];
  useEffect(() => {
    setWent((w) => w.filter((id) => calls.some((x) => x.id === id)));
    const shown = readShown();
    const fresh = calls.filter((x) => !shown.includes(x.id)).map((x) => x.id);
    const mine = calls.filter((x) => pressed.includes(x.id)).map((x) => x.id);
    if (mine.length) taken(mine);
    if (!fresh.length && !mine.length) return;
    keepShown([...shown, ...fresh]);
    if (fresh.length) setPulse((n) => n + 1);
    // A new ask takes the front of the folded island; while it shows one, the new waits behind it, counted.
    const front = showing.current ? mine : [...mine, ...fresh.filter((id) => !mine.includes(id))];
    setFirst((f) => [...front, ...f]);
    if (!open) setGrown(true);
  }, [ids, pressed.join(), open]);
  // The line of Today that needs the owner stands only in the folded line; a press grows the island into it.
  const [noted, setNoted] = useState(false);
  const line0 = parts.today?.[0];
  const note = !ask && !words && line0 ? line0 : undefined;
  const showAsk = grown && !!ask && !open;
  const showing = useRef(showAsk);
  showing.current = showAsk;
  const showNote = noted && !!note && !open && !showAsk;
  const unfolded = showAsk || showNote;
  useEffect(() => { if (grown && !ask) setGrown(false); }, [grown, !!ask]);
  useEffect(() => { if (noted && !note) setNoted(false); }, [noted, !!note]);
  const fold = () => { setGrown(false); setNoted(false); };
  const at = onToday(route);
  // An address of Today unfolds it over the desktop; a move to another screen folds it.
  useEffect(() => { if (at) setOpen(true); }, [at, route.params]);
  useEffect(() => onMove(() => { if (!onToday(parse(location.hash))) setOpen(false); }), []);
  const foldToday = () => {
    setOpen(false);
    if (at) go({ screen: 'apps' });
  };
  // A press outside or Esc folds all the island holds, in every state; folded asks stay as the pill with its count.
  useEffect(() => {
    if (!open && !unfolded) return;
    const out = open ? foldToday : fold;
    const key = (e: KeyboardEvent) => {
      if (e.key === 'Escape' && !e.defaultPrevented && !(e.target as Element | null)?.closest?.('[data-portal]')) out();
    };
    const down = (e: PointerEvent) => {
      const el = e.target as Element | null;
      if (el && !layer.current?.contains(el) && !el.closest('[data-portal]')) out();
    };
    window.addEventListener('keydown', key);
    document.addEventListener('pointerdown', down);
    return () => { window.removeEventListener('keydown', key); document.removeEventListener('pointerdown', down); };
  }, [open, at, unfolded]);
  // A press opens what waits for the owner: the stack of asks, else the question in words, else the line of Today
  // that needs the owner, else Today.
  const press = () => {
    if (open) foldToday();
    else if (unfolded) fold();
    else if (ask) setGrown(true);
    else if (words?.topic) openTopic(words.topic);
    else if (note) setNoted(true);
    else setOpen(true);
  };
  // The capsule morphs from the box it had to the one it takes, in pixels both ways, on a change of state or of its
  // content's size; a change while it morphs starts from where it is. spec: DSCR-032
  const box = useRef<HTMLDivElement>(null);
  const last = useRef<DOMRect | null>(null);
  const morph: () => void = useRef(() => {
    const el = box.current;
    if (!el) return;
    const run = el.getAnimations().find((x) => x.id === 'morph');
    const from = run ? el.getBoundingClientRect() : last.current;
    run?.cancel();
    const to = el.getBoundingClientRect();
    last.current = to;
    if (!from || still() || (Math.abs(to.width - from.width) < 1 && Math.abs(to.height - from.height) < 1)) return;
    const px = (r: DOMRect) => ({ width: `${r.width}px`, height: `${r.height}px` });
    const css = getComputedStyle(el);
    const spring = css.getPropertyValue('--island-spring').trim();
    const duration = parseFloat(css.getPropertyValue('--deck-duration-island-grow')) || 0;
    let grow: Animation;
    try {
      grow = el.animate([px(from), px(to)], { id: 'morph', duration, easing: spring || 'ease-out' });
    } catch {
      grow = el.animate([px(from), px(to)], { id: 'morph', duration, easing: 'ease-out' });
    }
    grow.onfinish = () => morph();
  }).current;
  const shape = `${showAsk}|${showNote}|${open}|${ask?.id ?? ''}|${phone}`;
  useLayoutEffect(morph, [shape]);
  useEffect(() => {
    const el = box.current;
    if (!el) return;
    // A change of the content morphs in the microtask after it, before a frame shows it; a change of layout alone, after.
    const settle = () => { if (!el.getAnimations().some((x) => x.id === 'morph')) morph(); };
    const mo = new MutationObserver(settle), ro = new ResizeObserver(settle);
    mo.observe(el, { subtree: true, childList: true, characterData: true, attributes: true });
    ro.observe(el);
    return () => { mo.disconnect(); ro.disconnect(); };
  }, []);
  const line = note ? note.title : SAID.has(state) ? a?.line : undefined;
  const count = state === 'ask' ? a?.count ?? 0 : 0;
  const label = [ask ? ask.headline || ask.what : words ? words.headline || words.what : note ? note.title : t('Today'), count > 1 && t('Waiting for you: {{n}}', { n: count })].filter(Boolean).join(' · ');
  return (
    <div ref={layer} className={s.place} data-phone={phone || undefined} data-island-layer>
      <div ref={box} className={s.island} data-island={state} data-grown={unfolded || undefined} data-today={open || undefined}>
        <button type="button" className={s.pill} onClick={press} aria-expanded={!calls.length && words ? undefined : unfolded || open}
          aria-label={label} data-island-pill>
          {!unfolded && <span className={s.dot} data-state={state} aria-hidden />}
          {!unfolded && line && <span className={s.line} data-island-line>{line}</span>}
          {count > 0 ? <span key={pulse} className={s.count} data-island-count data-pulse={pulse || undefined}>{count}</span> : <TodayDate />}
        </button>
        <div className={s.body} inert={!unfolded && !open}>
          <div className={s.inner}>
            {showAsk && <AskCard key={ask.id} ask={ask} className={s.card} onGone={() => setWent((l) => [...l, ask.id])} />}
            {showNote && <NoteCard key={note.kind} line={note} className={s.card} onDone={fold} />}
            {open && (
              <div className={s.sheet}>
                <div data-surface="panel"><TodayPanel route={at ? route : { screen: 'cockpit' }} phone={phone} onFold={foldToday}
                  asks={(parts.asks ?? []).filter((x) => !x.topic)} /></div>
              </div>
            )}
          </div>
        </div>
      </div>
    </div>
  );
}

// NoteCard is a line of Today the island grows into: its words and the server's buttons; a press that went folds it.
function NoteCard({ line, className, onDone }: { line: Line; className?: string; onDone: () => void }) {
  return (
    <Stack gap={8} className={className} data-island-note={line.kind} data-tone={line.tone}>
      <Group gap={6} wrap="nowrap" align="flex-start">
        <NamedIcon name={line.icon} fallback={line.title} size={16} />
        <Stack gap={2}>
          <Text size="sm" fw={650}>{line.title}</Text>
          {line.text && <Text size="sm" c="var(--deck-text-2)" className="deck-wrap">{line.text}</Text>}
        </Stack>
      </Group>
      <Group gap={6}>{(line.actions ?? []).map((a, i) => <NoteButton key={i} act={a} onDone={onDone} />)}</Group>
    </Stack>
  );
}

// NoteButton presses a button of a line once, without waiting for the run it starts, and says why it failed.
function NoteButton({ act, onDone }: { act: Action; onDone: () => void }) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const send = async () => {
    setBusy(true);
    setError('');
    const r = await run(act);
    setBusy(false);
    if (r.error) setError(r.error);
    else onDone();
  };
  return (
    <Failed error={error} onClose={() => setError('')}>
      <Button size="xs" variant="filled" loading={busy} leftSection={actionIcon(act)} data-verb={act.verb} onClick={() => void send()}>{act.label}</Button>
    </Failed>
  );
}
