import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { Button, Portal, Stack, Text, UnstyledButton } from '@mantine/core';
import { useForceUpdate, useTextSelection, useWindowEvent } from '@mantine/hooks';
import { IconArrowUpRight, IconCornerUpLeft } from '@tabler/icons-react';
import { useTranslation } from 'react-i18next';
import { chatData, type ChatData } from './chatData';
import type { ChatValue } from '../lib/catalog.gen';
import { useWidget } from '../lib/widget';
import { Port, type BlockPort } from '../screen/port';
import { run } from '../screen/press';
import { Unread } from '../screen/ScreenView';
import { Pending } from '../ui/Pending';
import { ActionButton } from '../ui/actions/ActionButton';
import { AskCard } from '../ui/AskCard';
import { Deki, useMascot, useMasterName } from '../ui/deki/Deki';
import { NamedIcon } from '../ui/NamedIcon';
import { QuestionPicker } from '../ui/QuestionPicker';
import s from './chat.module.css';
import { setTurnLive, tookDraft, tookTopic, useChatWish } from './chatStore';
import { Composer, type Quoting } from './Composer';
import { Feed } from './Feed';
import { Replying } from './Message';
import { TopicBar } from './TopicBar';
import { PaidModels, Turn } from './Turn';
import { WorkStrip } from './WorkStrip';
import { useAttachments } from '../hooks/useAttachments';
import { useInputHistory } from './useInputHistory';
import { useChatSend } from './useChatSend';
import { useStickToBottom } from './useStickToBottom';
import { useTopics } from './useTopics';
import { useVoiceState } from './voiceStore';
import { glyph } from '../theme/scales';

const NOTHING: Record<string, boolean> = {};

// ART is the height of Deki's picture over an empty chat in px: art, not a part on the scales.
const ART = 190;

// Empty is a topic without messages: Deki at rest, what to do, and what the module of the screen can be asked; while
// no model can answer, that and the way to add an account instead.
function Empty({ suggest, put, access }: { suggest: ChatData['suggest']; put: (text: string) => void; access?: ChatValue['access'] }) {
  const { t } = useTranslation();
  const mascot = useMascot();
  const name = useMasterName();
  const voice = useVoiceState();
  if (access) {
    return (
      <Stack align="center" gap="sm" className={s.empty} data-chat-empty data-chat-access>
        {mascot && <Deki pose="idle" size={ART} still />}
        <Text fz="xl" fw="var(--mantine-font-weight-bold)" ta="center">{access.title}</Text>
        {access.text && <Text size="sm" c="dimmed" ta="center">{access.text}</Text>}
        {(access.actions ?? []).map((a, i) => <ActionButton key={i} act={{ ...a, primary: true }} />)}
      </Stack>
    );
  }
  return (
    <Stack align="center" gap="sm" className={s.empty} data-chat-empty>
      {mascot && <Deki pose="idle" size={ART} still={voice.seconds === 0} />}
      <Text fz="xl" fw="var(--mantine-font-weight-bold)" ta="center">{t('What to do?')}</Text>
      <Text size="sm" c="dimmed" ta="center">{t('A task, a question or something to put into a module. {{name}} sees the screen you are on.', { name })}</Text>
      {suggest.length > 0 && (
        <Stack gap="xs" w="100%" mt="2xs">
          {suggest.map((x) => (
            <UnstyledButton key={x.text} className={s.suggest} onClick={() => put(x.text)} data-suggest>
              <span className={s.suggestIcon}><NamedIcon name={x.icon} fallback={x.text} size="sm" /></span>
              <span className="deck-grow">{x.text}</span>
              <IconArrowUpRight {...glyph('sm')} color="var(--mantine-color-dimmed)" />
            </UnstyledButton>
          ))}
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

// pickedOf is the text selected inside one message of the feed, its message and the point under it; none else.
function pickedOf(sel: Selection | null) {
  const text = sel?.toString().trim() ?? '';
  const of = (n: Node | null | undefined) => (n instanceof Element ? n : n?.parentElement)?.closest<HTMLElement>('[data-feed] [data-message-id]');
  const line = of(sel?.anchorNode);
  if (!sel || !text || !sel.rangeCount || !line || of(sel.focusNode) !== line) return undefined;
  const r = sel.getRangeAt(0).getBoundingClientRect();
  return { message: Number(line.dataset.messageId), text, x: r.left + r.width / 2, y: r.bottom };
}

// Picked offers to reply to the text selected inside one message of the feed, by a button under the selection.
function Picked({ onReply }: { onReply: (message: number, picked: string) => void }) {
  const { t } = useTranslation();
  const selection = useTextSelection();
  // A scroll moves the selection under the button, which follows it.
  const moved = useForceUpdate();
  useWindowEvent('scroll', moved, true);
  const at = pickedOf(selection);
  if (!at) return null;
  return (
    <Portal>
      <Button size="sm" className={s.picked} style={{ left: at.x, top: `calc(${at.y}px + var(--mantine-spacing-xs))` }} leftSection={<IconCornerUpLeft {...glyph('sm')} />}
        onMouseDown={(e) => e.preventDefault()} data-reply-picked
        onClick={() => { onReply(at.message, at.text); getSelection()?.removeAllRanges(); }}>
        {t('Answer')}
      </Button>
    </Portal>
  );
}

// Chat is the chat with the master: topics, the feed of one with what its turn asks and does, and the input; it fills
// the height of its place, presses and picks its topic through its port.
export function Chat({ value, port }: { value: ChatData; port?: BlockPort }) {
  const [text, setText] = useState('');
  // A draft the shell asks for stands in the input, not sent.
  const draft = useChatWish().draft;
  useEffect(() => {
    if (draft === undefined) return;
    setText(draft);
    tookDraft();
  }, [draft]);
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
            <TopicBar value={value} topics={topics} model={model} setModel={setModel} />
            <Feed messages={value.messages} stick={stick} empty={<Empty suggest={value.suggest} put={setText} access={value.access} />}>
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

// Parts are the values of deck's chat widget by the name of its out: the topic picked, the topics and the turn.
type Parts = { chat?: ChatValue; topics?: ChatValue; turn?: ChatValue };

// ChatWidget is deck's chat widget, read while visible by its in: the topic picked, else the one the shell asks for,
// else the newest; while the topic is empty, the module of the owner's screen, whose commands it suggests.
export function ChatWidget({ visible = true }: { visible?: boolean }) {
  const { t } = useTranslation();
  const wish = useChatWish();
  // topic is the in picked: 0 a new topic, none the newest until it shows one.
  const [topic, setTopic] = useState<number>();
  // input is the in last asked; it follows topic and project a render later, as they come of the read.
  const inOf = (project?: string) => JSON.stringify({ ...(topic !== undefined ? { topic } : {}), ...(project ? { project } : {}) });
  const [input, setInput] = useState(() => inOf(wish.screen.project));
  useEffect(() => {
    if (wish.topic === undefined) return;
    setTopic(wish.topic === 'new' ? 0 : wish.topic);
    tookTopic();
  }, [wish.topic]);
  const { value: parts, read, error, retry } = useWidget<Parts>({ widget: 'chat', in: input }, { partial: true, off: !visible });
  const shown = parts.chat?.topic?.id;
  // The newest topic once shown stays, so a topic started elsewhere does not take its place.
  useEffect(() => { if (topic === undefined && shown) setTopic(shown); }, [shown]);
  const empty = !parts.chat?.messages?.length;
  const project = empty ? wish.screen.project : undefined;
  const now = inOf(project);
  useEffect(() => setInput(now), [now]);
  const port = useMemo<BlockPort>(() => ({
    press: (a, given, key) => run(given ? { ...a, params: { ...a.params, ...given } } : a, key),
    read: (kind, c = {}) => { if (kind === 'in' && typeof c.topic === 'number') setTopic(c.topic); },
  }), []);
  if (!read) return error ? <Unread error={error} retry={retry} /> : <Pending text={t('Loading…')} lines={6} />;
  return <Chat value={chatData(parts.topics, parts.turn, parts.chat)} port={port} />;
}
