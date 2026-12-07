import { useState } from 'react';
import { IconSparkles } from '@tabler/icons-react';
import { useTranslation } from 'react-i18next';
import { useDeckWidget } from '../lib/widget';
import { useLook } from '../theme/look';
import { Deki, poseOf, useMascot, useMasterName } from '../ui/deki/Deki';
import s from './strip.module.css';

// Attention is what the strip reads of deck's one attention, as the island does: its state and how many.
interface Attention { state: string; line?: string; count: number }

// Line is a line of Today: what it says, its kind and its tone.
interface Line { kind: string; title: string; text?: string; tone?: string }

// Parts are the values of the strip widget: the attention and Today's first line.
interface Parts { attention: Attention; today: Line[] }

// Strip is deck's strip widget at the foot of every screen: one line of the mascot in the attention's state, Today's
// first line and how many wait; a press opens the chat with the master beside the screen, on a phone its sheet.
export function Strip({ phone, open, onChat }: { phone?: boolean; open: boolean; onChat: () => void }) {
  const { t } = useTranslation();
  const parts = useDeckWidget<Parts>('strip');
  const name = useMasterName();
  const mascot = useMascot();
  const { motion } = useLook();
  // wake plays the mascot's motion again as the pointer comes.
  const [wake, setWake] = useState(0);
  const state = parts.attention?.state ?? 'idle';
  const line = parts.today?.[0];
  const count = state === 'idle' ? 0 : parts.attention?.count ?? 0;
  const said = [t('Talk to {{name}}', { name }), line?.title, count > 0 && t('Waiting for you: {{n}}', { n: count })].filter(Boolean).join(' · ');
  return (
    <button type="button" className={s.strip} data-strip={state} data-surface="panel" data-phone={phone || undefined} onClick={onChat}
      onPointerEnter={(e) => { if (e.pointerType === 'mouse') setWake((n) => n + 1); }}
      aria-label={said} aria-expanded={open} data-chat-toggle>
      <span className={s.mascot} aria-hidden>
        {mascot ? <Deki pose={poseOf(state)} size={phone ? 30 : 34} still={!motion} wake={wake} /> : <IconSparkles size={18} />}
      </span>
      <span className={s.line} data-today-line={line?.kind} data-tone={line?.tone}>
        <span className={s.title}>{line?.title ?? name}</span>
        {line?.text && <span className={s.text}>{line.text}</span>}
      </span>
      {count > 0 && <span className={s.count} data-strip-count>{count}</span>}
    </button>
  );
}
