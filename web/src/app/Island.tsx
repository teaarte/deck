import { useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { openTopic } from '../chat/chatStore';
import { usePhone } from '../hooks/usePhone';
import { useDeckWidget } from '../lib/widget';
import { AskCard, type Ask } from '../ui/AskCard';
import { usePressAsks } from '../ui/actions/pressStore';
import s from './island.module.css';
import { go, onMove, onToday, useRoute } from './router';
import { TodayDate } from './TodayLead';
import { TodayPanel } from './TodayPanel';

// Attention is what the island reads of deck's one attention: its state, the line of that state and how many.
interface Attention { state: 'ask' | 'error' | 'chat' | 'done' | 'working' | 'idle'; line?: string; count: number }

// Parts are the values of the island widget: the attention and the first ask in deck's one shape of it.
interface Parts { attention?: Attention; ask?: (Ask & { topic?: number })[] }

// SAID are the states whose line the calm island says beside the date.
const SAID = new Set(['working', 'done', 'error', 'chat']);

// Island floats at the top centre over every screen: calm, a pill of the date and a dot of deck's attention; a press
// unfolds Today; an ask grows it into the ask's card, one at a time; a question in words opens the chat at its topic.
export function Island() {
  const { t } = useTranslation();
  const phone = usePhone();
  const route = useRoute();
  const parts = useDeckWidget<Parts>('island');
  // folded are the asks the owner folded; a new one grows the island.
  const [folded, setFolded] = useState<number[]>([]);
  const [open, setOpen] = useState(false);
  const layer = useRef<HTMLDivElement>(null);
  const a = parts.attention;
  const state = a?.state ?? 'idle';
  const ask = state === 'ask' ? parts.ask?.[0] : undefined;
  const words = ask?.topic ? ask : undefined;
  // An ask the press window shows has its one card there. spec: SCR-036, DSCR-032
  const pressed = usePressAsks().some((p) => p.id === ask?.id);
  // Today unfolded holds the asks too, so an ask grows the island only while Today is folded.
  const grown = !!ask && !words && !pressed && !folded.includes(ask.id) && !open;
  const at = onToday(route);
  // An address of Today unfolds it over the desktop; a move to another screen folds it.
  useEffect(() => { if (at) setOpen(true); }, [at, route.params]);
  useEffect(() => onMove(() => setOpen(false)), []);
  const fold = () => {
    setOpen(false);
    if (at) go({ screen: 'apps' });
  };
  useEffect(() => {
    if (!open) return;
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
  }, [open, at]);
  const press = () => {
    if (words?.topic) openTopic(words.topic);
    else if (open) fold();
    else if (ask) setFolded((f) => (grown ? [...f, ask.id] : f.filter((id) => id !== ask.id)));
    else setOpen(true);
  };
  const line = SAID.has(state) ? a?.line : undefined;
  const count = state === 'ask' ? a?.count ?? 0 : 0;
  const label = [ask ? ask.headline || ask.what : t('Today'), count > 1 && t('Waiting for you: {{n}}', { n: count })].filter(Boolean).join(' · ');
  return (
    <div ref={layer} className={s.place} data-phone={phone || undefined} data-island-layer>
      <div className={s.island} data-island={state} data-grown={grown || undefined} data-today={open || undefined} data-surface="panel">
        <button type="button" className={s.pill} onClick={press} aria-expanded={words ? undefined : grown || open}
          aria-label={label} data-island-pill>
          {!grown && <span className={s.dot} data-state={state} aria-hidden />}
          {!grown && <TodayDate />}
          {!grown && line && <span className={s.line} data-island-line>{line}</span>}
          {count > 0 && <span className={s.count} data-island-count>{count}</span>}
        </button>
        <div className={s.body} inert={!grown && !open}>
          <div className={s.inner}>
            {ask && !words && !pressed && !open && <AskCard key={ask.id} ask={ask} onLater={() => setFolded((f) => [...f, ask.id])} className={s.card} />}
            {open && <TodayPanel route={at ? route : { screen: 'cockpit' }} phone={phone} onFold={fold} />}
          </div>
        </div>
      </div>
    </div>
  );
}
