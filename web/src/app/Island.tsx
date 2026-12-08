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
import { usePressAsks } from '../ui/actions/pressStore';
import s from './island.module.css';
import { go, onMove, onToday, still, useRoute } from './router';
import { TodayDate } from './TodayDate';
import { TodayPanel } from './TodayPanel';

// Attention is what the island reads of deck's one attention: its state, the line of that state and how many.
interface Attention { state: 'ask' | 'error' | 'chat' | 'done' | 'working' | 'idle'; line?: string; count: number }

// Line is the first line of Today: what it says and the buttons the server gives it.
interface Line { kind: string; title: string; text?: string; icon?: string; tone?: string; actions?: Action[] }

// Parts are the values of the island widget: the attention, the open asks, oldest first, in deck's one shape, and
// the line of Today that needs the owner: no model can work as an agent, or the first setup. spec: MST-032
interface Parts { attention?: Attention; asks?: (Ask & { topic?: number })[]; today?: Line[] }

// SAID are the states whose line the calm island says beside the date.
const SAID = new Set(['working', 'done', 'error', 'chat']);

// Island floats at the top centre over every screen, a black capsule: calm, a dot of deck's attention, then the date and
// time or the count; a press unfolds Today; the call asks grow it into a stack of cards; a question opens the chat.
export function Island() {
  const { t } = useTranslation();
  const phone = usePhone();
  const route = useRoute();
  const parts = useDeckWidget<Parts>('island');
  // folded are the asks the owner folded, by Later or a press outside; a new one grows the island.
  const [folded, setFolded] = useState<number[]>([]);
  // answered are the asks whose answer went; the next of the stack shows until asks_list reads them gone.
  const [answered, setAnswered] = useState<number[]>([]);
  const pressed = usePressAsks();
  const [open, setOpen] = useState(false);
  const layer = useRef<HTMLDivElement>(null);
  const a = parts.attention;
  const state = a?.state ?? 'idle';
  const asks = state === 'ask' ? parts.asks ?? [] : [];
  const words = asks.find((x) => x.topic);
  // The call asks are the stack; one the press window shows has its one card there. spec: SCR-036, DSCR-032
  const calls = asks.filter((x) => !x.topic && !pressed.some((p) => p.id === x.id));
  const ask = calls.find((x) => !folded.includes(x.id) && !answered.includes(x.id));
  // A line that needs the owner grows the island after the asks, until a press outside folds it.
  const [aside, setAside] = useState<string[]>([]);
  const first = parts.today?.[0];
  const note = !ask && first && !aside.includes(first.kind) ? first : undefined;
  // Today unfolded holds the asks too, so an ask grows the island only while Today is folded.
  const grown = (!!ask || !!note) && !open;
  const foldAll = () => {
    if (ask) setFolded((f) => [...f, ...calls.map((x) => x.id)]);
    else if (note) setAside((l) => [...l, note.kind]);
  };
  const at = onToday(route);
  // An address of Today unfolds it over the desktop; a move to another screen folds it.
  useEffect(() => { if (at) setOpen(true); }, [at, route.params]);
  useEffect(() => onMove(() => setOpen(false)), []);
  const foldToday = () => {
    setOpen(false);
    if (at) go({ screen: 'apps' });
  };
  // A press outside or Esc folds the island in every state; folded asks stay as the pill with its count.
  useEffect(() => {
    if (!open && !grown) return;
    const fold = open ? foldToday : foldAll;
    const key = (e: KeyboardEvent) => {
      if (e.key === 'Escape' && !e.defaultPrevented && !(e.target as Element | null)?.closest?.('[data-portal]')) fold();
    };
    const down = (e: PointerEvent) => {
      const el = e.target as Element | null;
      if (el && !layer.current?.contains(el) && !el.closest('[data-portal]')) fold();
    };
    window.addEventListener('keydown', key);
    document.addEventListener('pointerdown', down);
    return () => { window.removeEventListener('keydown', key); document.removeEventListener('pointerdown', down); };
  }, [open, at, grown, calls.map((x) => x.id).join(), note?.kind]);
  // A press opens what waits for the owner: the folded stack again, else the question in words, else Today.
  const press = () => {
    if (open) foldToday();
    else if (grown) foldAll();
    else if (calls.some((x) => !answered.includes(x.id))) setFolded([]);
    else if (words?.topic) openTopic(words.topic);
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
  const shape = `${grown}|${open}|${ask?.id ?? ''}|${note?.kind ?? ''}|${phone}`;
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
  const line = SAID.has(state) ? a?.line : undefined;
  const count = state === 'ask' ? a?.count ?? 0 : 0;
  const label = [ask ? ask.headline || ask.what : note ? note.title : words ? words.headline || words.what : t('Today'), count > 1 && t('Waiting for you: {{n}}', { n: count })].filter(Boolean).join(' · ');
  return (
    <div ref={layer} className={s.place} data-phone={phone || undefined} data-island-layer>
      <div ref={box} className={s.island} data-island={state} data-grown={grown || undefined} data-today={open || undefined}>
        <button type="button" className={s.pill} onClick={press} aria-expanded={!calls.length && words ? undefined : grown || open}
          aria-label={label} data-island-pill>
          {!grown && <span className={s.dot} data-state={state} aria-hidden />}
          {!grown && line && <span className={s.line} data-island-line>{line}</span>}
          {count > 0 ? <span className={s.count} data-island-count>{count}</span> : <TodayDate />}
        </button>
        <div className={s.body} inert={!grown && !open}>
          <div className={s.inner}>
            {!open && ask && <AskCard key={ask.id} ask={ask} onLater={() => setFolded((f) => [...f, ask.id])} className={s.card}
              onHeld={() => setAnswered((l) => [...l, ask.id])} />}
            {!open && note && <NoteCard key={note.kind} line={note} className={s.card} onDone={() => setAside((l) => [...l, note.kind])} />}
            {open && (
              <div className={s.sheet}>
                <div data-surface="panel"><TodayPanel route={at ? route : { screen: 'cockpit' }} phone={phone} onFold={foldToday} /></div>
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
