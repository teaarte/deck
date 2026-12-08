import { useEffect, useLayoutEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { openTopic } from '../chat/chatStore';
import { usePhone } from '../hooks/usePhone';
import { useDeckWidget } from '../lib/widget';
import { AskCard, type Ask } from '../ui/AskCard';
import { usePressAsks } from '../ui/actions/pressStore';
import s from './island.module.css';
import { go, onMove, onToday, still, useRoute } from './router';
import { TodayDate } from './TodayLead';
import { TodayPanel } from './TodayPanel';

// Attention is what the island reads of deck's one attention: its state, the line of that state and how many.
interface Attention { state: 'ask' | 'error' | 'chat' | 'done' | 'working' | 'idle'; line?: string; count: number }

// Parts are the values of the island widget: the attention and the open asks, oldest first, in deck's one shape.
interface Parts { attention?: Attention; asks?: (Ask & { topic?: number })[] }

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
  // holding are the asks whose answer waits its moment to be taken back; the next of the stack shows meanwhile.
  const [holding, setHolding] = useState<number[]>([]);
  const pressed = usePressAsks();
  const [open, setOpen] = useState(false);
  const layer = useRef<HTMLDivElement>(null);
  const a = parts.attention;
  const state = a?.state ?? 'idle';
  const asks = state === 'ask' ? parts.asks ?? [] : [];
  const words = asks.find((x) => x.topic);
  // The call asks are the stack; one the press window shows has its one card there. spec: SCR-036, DSCR-032
  const calls = asks.filter((x) => !x.topic && !pressed.some((p) => p.id === x.id));
  const ask = calls.find((x) => !folded.includes(x.id) && !holding.includes(x.id));
  // Today unfolded holds the asks too, so an ask grows the island only while Today is folded.
  const grown = !!ask && !open;
  // A held card stays mounted, drawn as nothing, so its answer still goes once its moment passes.
  const cards = calls.filter((x) => x.id === ask?.id || holding.includes(x.id));
  const foldAll = () => setFolded((f) => [...f, ...calls.map((x) => x.id)]);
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
  }, [open, at, grown, calls.map((x) => x.id).join()]);
  // A press opens what waits for the owner: the folded stack again, else the question in words, else Today.
  const press = () => {
    if (open) foldToday();
    else if (grown) foldAll();
    else if (calls.some((x) => !holding.includes(x.id))) setFolded([]);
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
    const spring = getComputedStyle(el).getPropertyValue('--island-spring').trim();
    let grow: Animation;
    try {
      grow = el.animate([px(from), px(to)], { id: 'morph', duration: 520, easing: spring || 'ease-out' });
    } catch {
      grow = el.animate([px(from), px(to)], { id: 'morph', duration: 520, easing: 'ease-out' });
    }
    grow.onfinish = () => morph();
  }).current;
  const shape = `${grown}|${open}|${ask?.id ?? ''}|${phone}`;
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
  const label = [ask ? ask.headline || ask.what : words ? words.headline || words.what : t('Today'), count > 1 && t('Waiting for you: {{n}}', { n: count })].filter(Boolean).join(' · ');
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
            {!open && cards.map((x) => <AskCard key={x.id} ask={x} onLater={() => setFolded((f) => [...f, x.id])} className={s.card}
              onHeld={(h) => setHolding((l) => (h ? [...l, x.id] : l.filter((id) => id !== x.id)))} />)}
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
