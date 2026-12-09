import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { Alert, Button, Portal, Stack, Text, UnstyledButton } from '@mantine/core';
import { IconArrowUpRight, IconCornerUpLeft, IconPlayerPlay, IconSparkles } from '@tabler/icons-react';
import { useTranslation } from 'react-i18next';
import { chatData, type ChatData } from './chatData';
import type { Action, ChatValue } from '../lib/catalog.gen';
import { liveRead } from '../lib/live';
import type { Message } from '../lib/protocol.gen';
import { widgetParts, widgetTopics } from '../lib/widget';
import { Port, type BlockPort } from '../screen/port';
import { run } from '../screen/press';
import { Pending } from '../ui/Pending';
import { ActionButton } from '../ui/actions/ActionButton';
import { AskCard } from '../ui/AskCard';
import { Deki, useMascot, useMasterName } from '../ui/deki/Deki';
import { NamedIcon } from '../ui/NamedIcon';
import { QuestionPicker } from '../ui/QuestionPicker';
import s from './chat.module.css';
import { setTurnLive, tookTopic, useChatWish } from './chatStore';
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

const NOTHING: Record<string, boolean> = {};

const ICONS: Record<string, typeof IconSparkles> = { sparkles: IconSparkles, 'player-play': IconPlayerPlay };

// Access is the line of Today that no model can answer yet, with the button that adds an account.
export interface Access { title: string; text?: string; actions?: Action[] }

// Empty is a topic without messages: Deki at rest, what to do, and what the module of the screen can be asked; while
// no model can answer, that and the way to add an account instead.
function Empty({ suggest, put, access }: { suggest: ChatData['suggest']; put: (text: string) => void; access?: Access }) {
  const { t } = useTranslation();
  const mascot = useMascot();
  const name = useMasterName();
  const voice = useVoiceState();
  if (access) {
    return (
      <Stack align="center" gap="sm" className={s.empty} data-chat-empty data-chat-access>
        {mascot && <Deki pose="idle" size={190} still />}
        <Text fz={19} fw={700} ta="center">{access.title}</Text>
        {access.text && <Text size="sm" c="dimmed" ta="center">{access.text}</Text>}
        {(access.actions ?? []).map((a, i) => <ActionButton key={i} act={{ ...a, primary: true }} />)}
      </Stack>
    );
  }
  return (
    <Stack align="center" gap="sm" className={s.empty} data-chat-empty>
      {mascot && <Deki pose="idle" size={190} still={voice.seconds === 0} />}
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

// Chat is the chat with the master: topics, the feed of one with what its turn asks and does, and the input; it fills
// the height of its place, presses and picks its topic through its port.
export function Chat({ value, port, access }: { value: ChatData; port?: BlockPort; access?: Access }) {
  const [text, setText] = useState('');
  // model is the one picked for a new topic before its first message.
  const [model, setModel] = useState('');
  const topics = useTopics(value, port);
  const history = useInputHistory();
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
  const chat = useChatSend(value, port, {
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
  const live = value.turn?.state === 'running';
  useEffect(() => { setTurnLive(live); return () => setTurnLive(false); }, [live]);
  return (
    <Port.Provider value={port}>
      <PaidModels.Provider value={value.paid ?? NOTHING}>
        <Replying.Provider value={reply}>
          <Stack gap="sm" flex={1} h="100%" mih={0} data-chat>
            <TopicBar value={value} topics={topics} model={model} setModel={setModel} port={port} />
            <Feed messages={value.messages} stick={stick} empty={<Empty suggest={value.suggest} put={setText} access={access} />}>
              {value.questions.map((q) => (
                <div key={q.ask} className={s.question} data-question={q.ask}>
                  <QuestionPicker questions={q.questions} act={q.answer} />
                </div>
              ))}
              {value.asks.map((d) => <AskCard key={d.id} ask={d} className={s.decision} data-chat-ask={d.id} />)}
            </Feed>
            {value.turn && <Turn turn={value.turn} />}
            <WorkStrip running={value.running ?? []} recent={value.recent ?? []} iconOf={topics.iconOf} />
            <Picked onReply={reply} />
            <Composer text={text} setText={setText} files={files} busy={chat.busy} failed={chat.error} transcribe={value.transcribe}
              quote={quote} onUnquote={() => setQuote(undefined)} onNewTopic={() => topics.pick('new')}
              onSend={(detached) => { if (text.trim()) history.push(text.trim()); void chat.send(text, detached); }} onWalk={history.walk}
              onEdit={(v) => { setText(v); chat.forgetKey(); }} />
          </Stack>
        </Replying.Provider>
      </PaidModels.Provider>
    </Port.Provider>
  );
}

// Parts are the values of deck's chat widget by the name of its out: the topic picked, the topics, the turn and the
// line that no model can answer yet.
type Parts = { chat?: ChatValue; topics?: ChatValue; turn?: ChatValue; access?: Access[] };

// ChatWidget is deck's chat widget, read while visible by its in: the topic picked, else the one the shell asks for,
// else the newest; while the topic is empty, the module of the owner's screen, whose commands it suggests.
export function ChatWidget({ visible = true }: { visible?: boolean }) {
  const { t, i18n } = useTranslation();
  const wish = useChatWish();
  // topic is the in picked: 0 a new topic, none the newest until it shows one.
  const [topic, setTopic] = useState<number>();
  const [parts, setParts] = useState<Parts>();
  const [error, setError] = useState('');
  const [again, setAgain] = useState(0);
  useEffect(() => {
    if (wish.topic === undefined) return;
    setTopic(wish.topic === 'new' ? 0 : wish.topic);
    tookTopic();
  }, [wish.topic]);
  const shown = parts?.chat?.topic?.id;
  // The newest topic once shown stays, so a topic started elsewhere does not take its place.
  useEffect(() => { if (topic === undefined && shown) setTopic(shown); }, [shown]);
  const empty = !parts?.chat?.messages?.length;
  const project = empty ? wish.screen.project : undefined;
  const input = JSON.stringify({ ...(topic !== undefined ? { topic } : {}), ...(project ? { project } : {}) });
  useEffect(() => {
    if (!visible) return;
    return liveRead<Message>('deck.widget_get', { widget: 'chat', in: input }, (m) => {
      setError('');
      setParts((was) => ({ ...was, ...widgetParts<Parts>(m) }));
    }, (e) => setError((e as Error).message), widgetTopics, true);
  }, [visible, input, i18n.language, again]);
  const port = useMemo<BlockPort>(() => ({
    press: (a, given, key) => run(given ? { ...a, params: { ...a.params, ...given } } : a, key),
    read: (kind, c = {}) => { if (kind === 'in' && typeof c.topic === 'number') setTopic(c.topic); },
  }), []);
  if (!parts) {
    return error
      ? <Alert color="red" title={t('The screen could not be shown')} data-screen-error>{error}<div><Button size="xs" variant="light" mt="xs" onClick={() => setAgain((n) => n + 1)}>{t('Retry')}</Button></div></Alert>
      : <Pending text={t('Loading…')} lines={6} />;
  }
  return <Chat value={chatData(parts.topics, parts.turn, parts.chat)} port={port} access={parts.access?.[0]} />;
}
