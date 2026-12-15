import { useCallback, useEffect, useLayoutEffect, useRef, useState } from 'react';
import { Group, Stack, Text } from '@mantine/core';
import { IconCheck } from '@tabler/icons-react';
import { useClickOutside, useLocalStorage, useMergedRef, useMutationObserver, useWindowEvent } from '@mantine/hooks';
import { useTranslation } from 'react-i18next';
import type { Action } from '../lib/catalog.gen';
import type { Reply } from '../screen/press';
import { openTopic } from '../chat/chatStore';
import { usePhone } from '../hooks/usePhone';
import { useWidget } from '../lib/widget';
import { ActionButton } from '../ui/actions/ActionButton';
import { Failed } from '../ui/actions/Failed';
import { AskCard, type Ask } from '../ui/AskCard';
import { NamedIcon } from '../ui/NamedIcon';
import { taken, tell, usePressed, useTold } from '../ui/actions/pressStore';
import { usePress } from '../ui/actions/usePress';
import { tally } from '../lib/tally';
import s from './island.module.css';
import { go, onMove, onToday, parse, type Route, useToday } from './router';
import { morph } from '../motion/animate';
import { readEarly } from '../screen/useScreen';
import { TodayDate } from './TodayDate';
import { glyph } from '../theme/scales';
import { TodayPanel } from './TodayPanel';
import { useFollow } from './useChatLayout';

// State is the state of deck's one attention the island reads, with the line of that state.
type State = 'ask' | 'error' | 'chat' | 'done' | 'working' | 'idle';

// Line is the first line of Today: what it says and the buttons the server gives it.
interface Line { kind: string; title: string; text?: string; icon?: string; tone?: string; actions?: Action[] }

// Parts are the island widget's values: the attention's state and line, a page of the asks oldest first (later: set
// aside) and waiting, all of them, Today's line that needs the owner and auto, auto mode's line. spec: MST-032, GATE-041
interface Parts { state?: State; line?: string; asks?: (Ask & { topic?: number; later?: boolean })[]; waiting?: number; today?: Line[]; auto?: string }

// SAID are the states whose line the calm island says beside the date.
const SAID = new Set(['working', 'done', 'error', 'chat']);

// SHOWN keeps on this device the asks the island grew into, so a move between screens or a reload does not grow it again.
const SHOWN = 'deck.island.shown';

// SIGN is how long the island says an ask was answered, in milliseconds; TOLD, the line a call answered with.
const SIGN = 2500;
const TOLD = 6000;

const NONE: number[] = [];
const idsOf = (raw: string | undefined): number[] => {
  try {
    const v: unknown = JSON.parse(raw ?? '[]');
    return Array.isArray(v) ? v.filter((x): x is number => typeof x === 'number') : NONE;
  } catch {
    return NONE;
  }
};
const SHOWN_KEPT = { key: SHOWN, defaultValue: NONE, getInitialValueInEffect: false, deserialize: idsOf };

// CONTENT are the changes of the island's content that morph it.
const CONTENT: MutationObserverInit = { subtree: true, childList: true, characterData: true, attributes: true };

// ISLAND is the input of deck's island widget, which the dock reads too.
export const ISLAND = { widget: 'island' };

// TODAY is Today's address with no parameters, the one its panel shows away from it.
const TODAY: Route = { screen: 'cockpit' };

// POINTER is the press that folds the island when it lands outside.
const POINTER = ['pointerdown'];

// Island floats at the top centre, a black capsule of deck's attention: a press unfolds Today; a new ask, or one the
// owner's press made, grows it once into a stack of cards; a question opens the chat. spec: SCR-036, DSCR-032
export function Island() {
  const { t } = useTranslation();
  const phone = usePhone();
  const today = useToday();
  tally('island');
  const { value: parts, actions } = useWidget<Parts>(ISLAND);
  // grown is the stack of asks unfolded; went are the asks answered or set aside until asks_list reads them gone.
  const [grown, setGrown] = useState(false);
  const [went, setWent] = useState<number[]>([]);
  // first are the asks it grew for, those of the owner's presses before the new, shown before the others; pulse counts
  // the new asks, to pulse the count.
  const [first, setFirst] = useState<number[]>([]);
  const [pulse, setPulse] = useState(0);
  const pressed = usePressed();
  const [open, setOpen] = useState(false);
  const [shown, setShown] = useLocalStorage(SHOWN_KEPT);
  // The asks are the one source of what waits: their rows make the count, the cards and the state ask. spec: SCR-036
  const asks = (parts.asks ?? []).filter((x) => !x.later);
  const waiting = asks.filter((x) => !went.includes(x.id));
  // The rows are a page; waiting counts them all, less those answered here and not yet read gone.
  const count = Math.max(waiting.length, (parts.waiting ?? 0) - (asks.length - waiting.length));
  const state: State = count > 0 ? 'ask' : !parts.state || parts.state === 'ask' ? 'idle' : parts.state;
  const words = waiting.find((x) => x.topic);
  const calls = asks.filter((x) => !x.topic);
  const ids = calls.map((x) => x.id).join();
  const left = calls.filter((x) => !went.includes(x.id));
  const ask = first.map((id) => left.find((x) => x.id === id)).find((x) => !!x) ?? left[0];
  useEffect(() => {
    setWent((w) => w.filter((id) => calls.some((x) => x.id === id)));
    const fresh = calls.filter((x) => !shown.includes(x.id)).map((x) => x.id);
    const mine = calls.filter((x) => pressed.includes(x.id)).map((x) => x.id);
    if (mine.length) taken(mine);
    if (!fresh.length && !mine.length) return;
    setShown([...shown, ...fresh].slice(-200));
    if (fresh.length) setPulse((n) => n + 1);
    // A new ask takes the front of the folded island; while it shows one, the new waits behind it, counted.
    const front = showing.current ? mine : [...mine, ...fresh.filter((id) => !mine.includes(id))];
    setFirst((f) => [...front, ...f]);
    // A new ask grows the island only while no other waits; one the owner folded stays a row of the count.
    const others = calls.some((x) => !fresh.includes(x.id) && !mine.includes(x.id) && !went.includes(x.id));
    if (!open && (mine.length || !others)) setGrown(true);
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
  const at = !!today;
  // An address of Today unfolds it over the desktop; a move to another screen folds it.
  useEffect(() => { if (at) setOpen(true); }, [today]);
  useEffect(() => onMove(() => { if (!onToday(parse(location.hash))) setOpen(false); }), []);
  const foldToday = () => {
    setOpen(false);
    if (at) go({ screen: 'apps' });
  };
  // A press outside or Esc folds all the island holds, in every state; folded asks stay as the pill with its count.
  const out = (e: Event) => { if (!(e.target as Element | null)?.closest?.('[data-portal]')) (open ? foldToday : fold)(); };
  const layer = useClickOutside<HTMLDivElement>(out, POINTER, undefined, open || unfolded);
  useFollow(layer);
  useWindowEvent('keydown', (e) => { if (e.key === 'Escape' && (open || unfolded) && !e.defaultPrevented) out(e); });
  // A press opens what waits for the owner: the stack of asks, else the question in words, else the line of Today
  // that needs the owner, else Today.
  const press = () => {
    if (open) foldToday();
    else if (unfolded) fold();
    else if (ask) setGrown(true);
    else if (words?.topic) openTopic(words.topic);
    else if (note) setNoted(true);
    else {
      // Today's read goes with the press, and the island grows at once, its screen streaming in. spec: SCR-036
      readEarly(TODAY);
      setOpen(true);
    }
  };
  // The capsule morphs from the box and corners it had to those it takes, on a change of state or of its content's
  // size; a change while it morphs turns that move from where it is. spec: DSCR-032
  const box = useRef<HTMLDivElement>(null);
  const shape = `${showAsk}|${showNote}|${open}|${ask?.id ?? ''}|${phone}`;
  useLayoutEffect(() => { if (box.current) morph(box.current); }, [shape]);
  // A change of the content morphs in the microtask after it, before a frame shows it; a change of layout alone, after.
  const content = useMutationObserver<HTMLDivElement>(useCallback(() => { if (box.current) morph(box.current); }, []), CONTENT);
  const boxRef = useMergedRef(box, content);
  useEffect(() => {
    const el = box.current;
    if (!el) return;
    const ro = new ResizeObserver(() => { if (!el.getAnimations().some((x) => x.id === 'morph')) morph(el); });
    ro.observe(el);
    return () => ro.disconnect();
  }, []);
  // An answer the owner's press gave, or the line a call answered with, leaves a short sign on the pill. spec: SCR-041
  const told = useTold();
  const [sign, setSign] = useState(false);
  useEffect(() => {
    if (!told.n) return;
    setSign(true);
    const t = setTimeout(() => setSign(false), told.line ? TOLD : SIGN);
    return () => clearTimeout(t);
  }, [told.n]);
  const line = note ? note.title : SAID.has(state) ? parts.line : undefined;
  // Allow all allows once every request the stack holds; those a press may not answer stay. spec: SCR-041
  const all = actions.find((x) => x.role === 'all');
  const allowAll = left.filter((x) => x.kind === 'call' && !x.expired).length > 1 ? all : undefined;
  const off = parts.auto ? actions.find((x) => x.role === 'manual') : undefined;
  const label = [ask ? ask.headline || ask.what : words ? words.headline || words.what : note ? note.title : t('Today'), count > 1 && t('Waiting for you: {{n}}', { n: count })].filter(Boolean).join(' · ');
  return (
    <div ref={layer} className={s.place} data-phone={phone || undefined} data-island-layer>
      <div ref={boxRef} className={s.island} data-island={state} data-grown={unfolded || undefined} data-today={open || undefined}>
        <div className={s.head}>
          <button type="button" className={s.pill} onClick={press} aria-expanded={!calls.length && words ? undefined : unfolded || open}
            aria-label={label} data-island-pill>
            {!unfolded && <span className={s.dot} data-state={state} aria-hidden />}
            {sign ? <span className={s.line} role="status" data-island-answered={told.line} data-told={told.line ? true : undefined}><IconCheck {...glyph('xs')} aria-hidden /> {told.line || t('Answered')}</span>
              : !unfolded && line && <span className={s.line} data-island-line>{line}</span>}
            {count > 0 ? <span key={pulse} className={s.count} data-island-count data-pulse={pulse || undefined}>{count}</span> : !(sign && told.line) && <TodayDate />}
          </button>
          {off && !unfolded && !open && <AutoOff act={off} line={parts.auto!} />}
        </div>
        <div className={s.body} inert={!unfolded && !open}>
          <div className={s.inner}>
            {showAsk && allowAll && <AllowAll act={allowAll} count={count} params={{ ask: left[0].id, also: left.slice(1).map((x) => x.id) }}
              onGone={(got) => setWent((w) => [...w, ...got])} />}
            {showAsk && <AskCard key={ask.id} ask={ask} className={s.card} onGone={() => setWent((l) => [...l, ask.id])} />}
            {showNote && <NoteCard key={note.kind} line={note} className={s.card} onDone={fold} />}
            {open && (
              <div className={s.sheet}>
                <div data-surface="panel"><TodayPanel route={today ?? TODAY} onFold={foldToday}
                  asks={parts.asks ?? []} /></div>
              </div>
            )}
          </div>
        </div>
      </div>
    </div>
  );
}

// AllowAll is the head of the stack of asks: how many wait and the one press that allows each a press may answer; the
// asks its answer names answered leave the stack at once.
function AllowAll({ act, count, params, onGone }: { act: Action; count: number; params: Record<string, unknown>; onGone: (ids: number[]) => void }) {
  const { t } = useTranslation();
  const went = (r: Reply) => {
    tell();
    onGone((r.result as { answered?: number[] } | undefined)?.answered ?? []);
  };
  return (
    <Group justify="space-between" gap="xs" wrap="nowrap" className={s.stackHead} data-allow-all>
      <Text size="xs" fw="var(--mantine-font-weight-bold)" c="dimmed" truncate>{t('Waiting for you: {{n}}', { n: count })}</Text>
      <div className={s.allowAll}><ActionButton act={act} params={params} went={went} /></div>
    </Group>
  );
}

// AutoOff says beside the calm island that auto mode is on; one press turns it off, after which every request asks.
function AutoOff({ act, line }: { act: Action; line: string }) {
  const { t } = useTranslation();
  const { busy, label, send, error, clear } = usePress(act);
  return (
    <Failed error={error} onClose={clear}>
      <button type="button" className={s.auto} title={line} aria-label={`${line} · ${label}`} disabled={busy} onClick={() => void send()}
        data-island-auto>
        <NamedIcon name="bolt" fallback="A" size="xs" />
        <span>{t('Auto mode')}</span>
        <NamedIcon name="x" fallback="x" size="xs" />
      </button>
    </Failed>
  );
}

// NoteCard is a line of Today the island grows into: its words and the server's buttons, filled; a press whose call
// went folds it.
function NoteCard({ line, className, onDone }: { line: Line; className?: string; onDone: () => void }) {
  return (
    <Stack gap="xs" className={className} data-island-note={line.kind} data-tone={line.tone}>
      <Group gap="xs" wrap="nowrap" align="flex-start">
        <NamedIcon name={line.icon} fallback={line.title} size="sm" />
        <Stack gap="3xs">
          <Text size="sm" fw="var(--mantine-font-weight-medium)">{line.title}</Text>
          {line.text && <Text size="sm" c="var(--deck-text-2)" className="deck-wrap">{line.text}</Text>}
        </Stack>
      </Group>
      <Group gap="xs">{(line.actions ?? []).map((a, i) => <ActionButton key={i} act={{ ...a, primary: true }} went={onDone} />)}</Group>
    </Stack>
  );
}
