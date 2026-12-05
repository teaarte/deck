import { useCallback, useEffect, useRef, useState } from 'react';
import type { ComponentContext } from '@a2ui/web_core/v0_9';
import { Button, Code, Group, Portal, Stack, Text, UnstyledButton } from '@mantine/core';
import { IconArrowUpRight, IconCornerUpLeft, IconHandStop, IconPlayerPlay, IconSparkles } from '@tabler/icons-react';
import { useTranslation } from 'react-i18next';
import { useRoute } from '../app/router';
import type { ChatData } from './chatData';
import { readBlock } from '../screen/press';
import { ActionButton } from '../ui/actions/ActionButton';
import { Holding } from '../ui/actions/undo';
import { Deadline } from '../ui/Deadline';
import { Deki, useMascot, useMasterName } from '../ui/deki/Deki';
import { Details } from '../ui/Details';
import { NamedIcon } from '../ui/NamedIcon';
import { QuestionPicker } from '../ui/QuestionPicker';
import s from './chat.module.css';
import { setTurnLive } from './chatStore';
import { Composer, type Quoting } from './Composer';
import { Feed } from './Feed';
import { Replying } from './Message';
import { TopicBar } from './TopicBar';
import { PaidModels, Turn } from './Turn';
import { WorkStrip } from './WorkStrip';
import { useAttachments } from './useAttachments';
import { useInputHistory } from './useInputHistory';
import { useChatSend } from './useChatSend';
import { useStickToBottom } from './useStickToBottom';
import { useTopics } from './useTopics';
import { useVoiceState } from './voiceStore';

type Decision = ChatData['asks'][number];

const NOTHING: Record<string, boolean> = {};

const ICONS: Record<string, typeof IconSparkles> = { sparkles: IconSparkles, 'player-play': IconPlayerPlay };

// Empty is a topic without messages: Deki at rest, what to do, and what the module of the screen can be asked.
function Empty({ suggest, put }: { suggest: ChatData['suggest']; put: (text: string) => void }) {
  const { t } = useTranslation();
  const mascot = useMascot();
  const name = useMasterName();
  const voice = useVoiceState();
  return (
    <Stack align="center" gap="sm" className={s.empty} data-chat-empty>
      {mascot && <Deki pose={voice.seconds > 0 ? 'listen' : 'chill'} size={190} still={voice.seconds === 0} />}
      <Text fz={19} fw={700} ta="center">{t('What to do?')}</Text>
      <Text size="sm" c="dimmed" ta="center">{t('A task, a question or something to put into a module. {{name}} sees the screen you are on.', { name })}</Text>
      {suggest.length > 0 && (
        <Stack gap={8} w="100%" mt={4}>
          {suggest.map((x) => {
            const Icon = ICONS[x.icon];
            return (
              <UnstyledButton key={x.text} className={s.suggest} onClick={() => put(x.text)} data-suggest>
                <span className={s.suggestIcon}>{Icon ? <Icon size={17} /> : <NamedIcon name={x.icon} fallback={x.text} size={17} />}</span>
                <span className="deck-grow">{x.text}</span>
                <IconArrowUpRight size={14} opacity={0.5} />
              </UnstyledButton>
            );
          })}
        </Stack>
      )}
    </Stack>
  );
}

// DecisionCard is what the turn waits for the owner to decide, in the topic: what, why and who asks, its details and
// its buttons; it steps aside while an answer that holds may still be taken back.
function DecisionCard({ d }: { d: Decision }) {
  const { t } = useTranslation();
  const [held, setHeld] = useState(false);
  if (held) return null;
  const change = d.change || (d.diff ? '' : d.where);
  const details = [d.read ?? '', d.by ?? '', d.command ?? '', d.change && d.where !== d.change ? d.where : '',
    d.payload !== undefined && d.payload !== null ? JSON.stringify(d.payload, null, 2) : ''].filter(Boolean).join('\n');
  return (
    <Stack gap={8} className={s.decision} data-chat-ask={d.id} data-kind={d.kind}>
      <Group justify="space-between" gap="xs" wrap="nowrap">
        <Group gap={6} className={s.decisionHead} wrap="nowrap">
          <IconHandStop size={15} />
          <Text size="xs" fw={700}>{d.expired ? t('Expired') : t('Your yes is needed')}</Text>
        </Group>
        {d.expires_at && !d.expired && <Deadline until={d.expires_at} />}
      </Group>
      <Stack gap={2}>
        <Text size="sm" fw={650} data-headline>{d.headline || d.what}</Text>
        {d.why && <Text size="sm" c="var(--deck-text-2)" className="deck-wrap" data-why>{d.why}</Text>}
        {d.waits && <Text size="sm" c="var(--deck-text-2)" className="deck-wrap" data-waits>{d.waits}</Text>}
        {change && <Text size="sm" className="deck-pre" data-change>{change}</Text>}
        {d.diff && <Code block mah={240} style={{ overflow: 'auto' }} data-diff>{d.diff}</Code>}
        <Text size="xs" c="dimmed">{[d.who && t('Asked by {{who}}', { who: d.who }), d.project].filter(Boolean).join(' · ')}</Text>
      </Stack>
      {details && <Details text={details} />}
      <Holding.Provider value={setHeld}>
        <Group gap={6}>{d.actions.map((a, i) => <ActionButton key={i} act={a} />)}</Group>
      </Holding.Provider>
    </Stack>
  );
}

const SEP = String.raw`(?:[\s*_\x60~#>|!\[\]()-]|\]\([^)\s]*\))*`;

// sourceOf is the part of a message's own text a selection on the screen shows: the words picked with the marks of
// markdown between them, so the server finds it in the text; undefined when it is not there.
function sourceOf(text: string, picked: string): string | undefined {
  const words = picked.split(/\s+/).filter(Boolean);
  if (!words.length) return undefined;
  const plain = words.join(' ');
  if (text.split(/\s+/).join(' ').includes(plain)) return plain;
  const found = new RegExp(words.map((w) => w.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')).join(SEP)).exec(text);
  return found?.[0];
}

// Picked offers to reply to the text selected inside one message of the feed, by a button under the selection.
function Picked({ onReply }: { onReply: (message: number, picked: string) => void }) {
  const { t } = useTranslation();
  const [at, setAt] = useState<{ message: number; text: string; x: number; y: number }>();
  useEffect(() => {
    const look = () => {
      const sel = getSelection();
      const text = sel?.toString().trim() ?? '';
      const of = (n: Node | null | undefined) => (n instanceof Element ? n : n?.parentElement)?.closest<HTMLElement>('[data-feed] [data-message-id]');
      const line = of(sel?.anchorNode);
      if (!sel || !text || !sel.rangeCount || !line || of(sel.focusNode) !== line) { setAt(undefined); return; }
      const r = sel.getRangeAt(0).getBoundingClientRect();
      setAt({ message: Number(line.dataset.messageId), text, x: r.left + r.width / 2, y: r.bottom });
    };
    document.addEventListener('selectionchange', look);
    document.addEventListener('scroll', look, true);
    return () => {
      document.removeEventListener('selectionchange', look);
      document.removeEventListener('scroll', look, true);
    };
  }, []);
  if (!at) return null;
  return (
    <Portal>
      <Button size="compact-sm" className={s.picked} style={{ left: at.x, top: at.y + 8 }} leftSection={<IconCornerUpLeft size={14} />}
        onMouseDown={(e) => e.preventDefault()} data-reply-picked
        onClick={() => { onReply(at.message, at.text); getSelection()?.removeAllRanges(); setAt(undefined); }}>
        {t('Answer')}
      </Button>
    </Portal>
  );
}

// Chat is the chat with the master: topics, the feed of one with what its turn asks and does, and the input.
export function Chat({ value, context }: { value: ChatData; context: ComponentContext }) {
  const [text, setText] = useState('');
  // model is the one picked for a new topic before its first message.
  const [model, setModel] = useState('');
  const topics = useTopics(value, context);
  const history = useInputHistory();
  const route = useRoute();
  const stick = useStickToBottom(value.messages[value.messages.length - 1]?.id, (value.turn?.lines.length ?? 0) + value.asks.length + value.questions.length, value.topic?.id);
  const forget = useRef(() => undefined as void);
  // quote is what of a message of the topic the message being written replies to; a topic of its own drops it.
  const [quote, setQuote] = useState<Quoting>();
  useEffect(() => setQuote(undefined), [value.topic?.id]);
  const messages = useRef(value.messages);
  messages.current = value.messages;
  const reply = useCallback((message: number, picked?: string) => {
    const m = messages.current.find((x) => x.id === message);
    if (!m) return;
    const part = picked ? sourceOf(m.text, picked) : undefined;
    setQuote({ message, text: part ?? m.text.trim(), part });
  }, []);
  const files = useAttachments(() => forget.current());
  const chat = useChatSend(value, {
    before: stick.follow,
    files: files.ids,
    model: () => (value.topic ? '' : model),
    quote: () => (quote && value.topic ? { message: quote.message, ...(quote.part ? { text: quote.part } : {}) } : undefined),
    sent: (topic) => {
      setText('');
      setQuote(undefined);
      setModel('');
      files.clear();
      stick.keep();
      topics.pick(String(topic));
    },
  });
  forget.current = chat.forgetKey;
  const empty = value.messages.length === 0;
  // An empty topic suggests what the module of the screen the owner is on can be asked.
  const project = useRef<string>('');
  useEffect(() => {
    const p = route.project ?? '';
    if (!empty || p === project.current) return;
    project.current = p;
    readBlock(context, 'filter', { field: 'project', value: p });
  }, [empty, route.project]);
  const live = value.turn?.state === 'running';
  useEffect(() => { setTurnLive(live); return () => setTurnLive(false); }, [live]);
  return (
    <PaidModels.Provider value={value.paid ?? NOTHING}>
      <Replying.Provider value={reply}>
        <Stack gap="sm" h="calc(100dvh - 190px)" mih={360} data-chat>
          <TopicBar value={value} topics={topics} model={model} setModel={setModel} />
          <Feed messages={value.messages} stick={stick} empty={<Empty suggest={value.suggest} put={setText} />}>
            {value.questions.map((q) => (
              <div key={q.ask} className={s.question} data-question={q.ask}>
                <QuestionPicker questions={q.questions} act={q.answer} />
              </div>
            ))}
            {value.asks.map((d) => <DecisionCard key={d.id} d={d} />)}
          </Feed>
          {value.turn && <Turn turn={value.turn} />}
          <WorkStrip running={value.running ?? []} recent={value.recent ?? []} iconOf={topics.iconOf} />
          <Picked onReply={reply} />
          <Composer text={text} setText={setText} files={files} busy={chat.busy} transcribe={value.transcribe}
            quote={quote} onUnquote={() => setQuote(undefined)} onNewTopic={() => topics.pick('new')}
            onSend={(detached) => { if (text.trim()) history.push(text.trim()); void chat.send(text, detached); }} onWalk={history.walk}
            onEdit={(v) => { setText(v); chat.forgetKey(); }} />
        </Stack>
      </Replying.Provider>
    </PaidModels.Provider>
  );
}
