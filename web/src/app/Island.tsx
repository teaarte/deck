import { useEffect, useState } from 'react';
import { IconAlertCircleFilled, IconHandStop } from '@tabler/icons-react';
import { useTranslation } from 'react-i18next';
import { openTopic } from '../chat/chatStore';
import { liveRead } from '../lib/live';
import type { Message } from '../lib/protocol.gen';
import { AskCard, type Ask } from '../ui/AskCard';
import { useMasterName } from '../ui/deki/Deki';
import { Glyph } from '../ui/Glyph';
import s from './island.module.css';

// Attention is what the island reads of deck's one attention: its state, the line of that state and how many.
interface Attention { state: 'ask' | 'error' | 'chat' | 'done' | 'working' | 'idle'; line?: string; count: number }

// Parts are the values of the island widget: the attention and the first ask in deck's one shape of it.
interface Parts { attention?: Attention; ask?: (Ask & { topic?: number })[] }

const partsOf = (m: Message): Parts => ('root' in m ? (m.data[m.root]?.value ?? {}) as Parts : {});
// topicsOf are the topics the root of the island names, after which it is read again.
const topicsOf = (m: Message) => ('root' in m ? (m.nodes[m.root]?.props as { topics?: string[] } | undefined)?.topics : undefined);

// Island is deck's island widget: calm, it says what runs or waits in one line; an ask grows it from its corner into
// the ask's card, one at a time, and folding keeps it counted; a question in words opens the chat at its topic.
export function Island({ phone }: { phone?: boolean }) {
  const { t, i18n } = useTranslation();
  const name = useMasterName();
  const [parts, setParts] = useState<Parts>({});
  // folded are the asks the owner folded; a new one grows the island.
  const [folded, setFolded] = useState<number[]>([]);
  useEffect(() => liveRead<Message>('deck.widget_get', { widget: 'island' }, (m) => setParts(partsOf(m)), undefined, topicsOf),
    [i18n.language]);
  const a = parts.attention;
  const state = a?.state ?? 'idle';
  const ask = state === 'ask' ? parts.ask?.[0] : undefined;
  const words = ask?.topic ? ask : undefined;
  const grown = !!ask && !words && !folded.includes(ask.id);
  const fold = () => ask && setFolded((f) => [...f, ask.id]);
  const press = () => {
    if (words?.topic) openTopic(words.topic);
    else if (ask) setFolded((f) => (grown ? [...f, ask.id] : f.filter((id) => id !== ask.id)));
  };
  const line = (ask && (ask.headline || ask.what)) || a?.line || name;
  const count = state === 'idle' ? 0 : a?.count ?? 0;
  const mark = state === 'ask' ? <IconHandStop size={15} /> : state === 'error'
    ? <IconAlertCircleFilled size={15} color="var(--mantine-color-red-6)" /> : <Glyph busy={state === 'working' || state === 'chat'} />;
  const head = (
    <>
      {!grown && <span className={s.mark} aria-hidden>{mark}</span>}
      {!grown && <span className={s.line} data-island-line>{line}</span>}
      {count > 0 && <span className={s.count} data-island-count>{count}</span>}
    </>
  );
  return (
    <div className={s.place} data-phone={phone || undefined}>
      <div className={s.island} data-island={state} data-grown={grown || undefined} data-surface="panel">
        {ask ? (
          <button type="button" className={s.pill} onClick={press} aria-expanded={words ? undefined : grown}
            aria-label={count > 1 ? `${line} · ${t('Waiting for you: {{n}}', { n: count })}` : undefined} data-island-pill>{head}</button>
        ) : <div className={s.pill} data-island-pill>{head}</div>}
        <div className={s.body} inert={!grown}>
          <div className={s.inner}>
            {ask && !words && <AskCard key={ask.id} ask={ask} onLater={fold} className={s.card} />}
          </div>
        </div>
      </div>
    </div>
  );
}
