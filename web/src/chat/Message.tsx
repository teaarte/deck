import { createContext, lazy, memo, Suspense, useContext, useState, type MouseEvent } from 'react';
import { ActionIcon, Badge, Group, Stack, Text, Tooltip, UnstyledButton } from '@mantine/core';
import { IconCornerUpLeft, IconHelpCircle, IconPaperclip, IconTrash } from '@tabler/icons-react';
import { useTranslation } from 'react-i18next';
import type { Action } from '../lib/catalog.gen';
import { formatted, sentAt, toneColor } from '../lib/format';
import type { ChatData } from './chatData';
import { ActionButton } from '../ui/actions/ActionButton';
import { ActionIconButton } from '../ui/actions/ActionIconButton';
import { DekiHead, useMascot, useMasterName } from '../ui/deki/Deki';
import { CopyText } from '../ui/CopyText';
import { Details } from '../ui/Details';
import { Markdown } from '../ui/Markdown';
import { still } from '../motion/still';
import s from './chat.module.css';
import { ModelMark } from './Turn';
import { Shown } from './Shown';

import { Thumb } from '../blocks/media/Thumb';
import { control, glyph } from '../theme/scales';

const Media = lazy(() => import('../blocks/media/Media').then((m) => ({ default: m.Media })));
const Lightbox = lazy(() => import('../blocks/media/Lightbox').then((m) => ({ default: m.Lightbox })));

type ChatMessage = ChatData['messages'][number];
type WorkValue = NonNullable<ChatMessage['work']>;

// cost is a price in dollars.
const cost = (usd: number) => formatted(usd, { format: 'money', currency: 'USD' });

// Meta is how a reply went in one line, the mark of its model, cost, time and steps, and when it was written.
function Meta({ w, at }: { w?: WorkValue; at: string }) {
  const { t } = useTranslation();
  const parts = w ? [w.cost_usd !== undefined ? cost(w.cost_usd) : '',
    w.subscription_usd !== undefined ? t('subscription ≈ {{cost}}', { cost: cost(w.subscription_usd) }) : '',
    t('worked {{time}}', { time: formatted(w.seconds, { format: 'duration' }) }), w.steps > 0 ? t('Steps: {{count}}', { count: w.steps }) : ''] : [];
  const name = w ? w.provider || w.model || '' : '';
  return (
    <Group gap="xs" wrap="nowrap" miw={0} data-work-meta>
      {name && <ModelMark name={name} logo={w?.logo} size="xs" />}
      <Text size="xs" c="dimmed" truncate>{[...parts, sentAt(at)].filter(Boolean).join(' · ')}</Text>
    </Group>
  );
}

type Told = NonNullable<ChatMessage['told']>;

// Told is a work started from the topic, one message of deck told again in place: a quiet line while it waits or
// runs, its result whole as a message of the master when done, or why it failed with what it left and its go-on.
function Told({ m, told }: { m: ChatMessage; told: Told }) {
  const { t } = useTranslation();
  const mascot = useMascot();
  const onReply = useContext(Replying);
  const open = <ActionButton act={told.open} />;
  if (told.state === 'done' && m.text) {
    return (
      <div className={`${s.masterLine} ${s.toldDone}`} data-message="deck" data-message-id={m.id} data-told={told.state} data-tone={told.tone} data-avatar={mascot || undefined}>
        {mascot && <span className={s.avatar}><DekiHead size={control('sm')} /></span>}
        <div data-told-result><Markdown text={m.text} /></div>
        <Group gap="2xs" mt="3xs" data-told-tools>
          {open}
          <CopyText text={m.text} />
          <ReplyTo onReply={() => onReply(m.id)} />
        </Group>
      </div>
    );
  }
  const head = (
    <Text size={told.tone === 'error' ? 'sm' : 'xs'} fw={told.tone === 'error' ? 'var(--mantine-font-weight-medium)' : undefined} c={told.tone === 'error' ? undefined : 'dimmed'} truncate data-told-head>
      {t('Work {{work}}:', { work: `${told.project}.${told.command}` })} <Text span c={toneColor(told.tone) ?? 'dimmed'} inherit>{told.word}</Text>
    </Text>
  );
  if (told.tone !== 'error') {
    return (
      <Group gap="xs" wrap="nowrap" justify="space-between" className={s.toldLine} data-message="deck" data-told={told.state} data-tone={told.tone}>
        {head}
        {open}
      </Group>
    );
  }
  return (
    <Stack gap="xs" className={s.told} data-message="deck" data-told={told.state} data-tone={told.tone}>
      <Group gap="xs" wrap="nowrap" justify="space-between">
        {head}
        {open}
      </Group>
      {told.reason && <Text size="sm">{told.reason}</Text>}
      {told.error && <Details text={told.error} />}
      {!!told.left?.length && <Left undo={told.left} />}
      {told.go && <Group gap="xs"><ActionButton act={told.go} /></Group>}
    </Stack>
  );
}

// Left is what a work that broke off left, each with the button that takes it back.
function Left({ undo }: { undo: { text: string; action: Action }[] }) {
  const { t } = useTranslation();
  return (
    <Stack gap="2xs" data-left>
      <Text size="xs" fw="var(--mantine-font-weight-medium)">{t('What it left')}</Text>
      {undo.map((u, i) => (
        <Group key={i} gap="xs" wrap="nowrap" justify="space-between" className={s.left}>
          <Text size="xs" lineClamp={2}>{u.text}</Text>
          <ActionButton act={u.action} />
        </Group>
      ))}
    </Stack>
  );
}

type Quote = NonNullable<ChatMessage['quote']>;

// markOriginal scrolls the feed to the message a quote names and marks it for its animation; a message no longer in the
// feed is not there to show.
function markOriginal(message: number) {
  const el = document.querySelector<HTMLElement>(`[data-message-id="${message}"]`);
  if (!el) return;
  el.scrollIntoView({ block: 'center', behavior: still() ? 'auto' : 'smooth' });
  el.dataset.marked = '';
  void Promise.allSettled(el.getAnimations().map((a) => a.finished)).then(() => delete el.dataset.marked);
}

// Quoted is the message, or the part of it, a message of the owner replies to; a press shows the original.
function Quoted({ q }: { q: Quote }) {
  const { t } = useTranslation();
  const master = useMasterName();
  return (
    <UnstyledButton className={s.quote} onClick={() => markOriginal(q.message)} data-quote={q.message}>
      <Text size="xs" fw="var(--mantine-font-weight-medium)" truncate>{q.role === 'owner' ? t('You') : q.role === 'master' ? master : 'deck'}</Text>
      <Text size="xs" lineClamp={3} className="deck-wrap">{q.text}</Text>
    </UnstyledButton>
  );
}

// ReplyTo is the button that replies to a message with it quoted whole.
function ReplyTo({ onReply }: { onReply: () => void }) {
  const { t } = useTranslation();
  return (
    <Tooltip label={t('Answer')}>
      <ActionIcon variant="subtle" color="gray" size="sm" onClick={onReply} aria-label={t('Answer')} data-reply-to><IconCornerUpLeft {...glyph('sm')} /></ActionIcon>
    </Tooltip>
  );
}

// Replying quotes a message of the topic in the message being written.
export const Replying = createContext<(message: number) => void>(() => undefined);

type Reply = NonNullable<ChatMessage['reply']>;
type Cut = NonNullable<Reply['cut']>;

// Broken is a reply that broke off or the owner stopped: why in words, how far it got, what it left with its undo,
// and the providers it can go again on.
function Broken({ cut, reply }: { cut: Cut; reply: Reply }) {
  const { t } = useTranslation();
  const head = cut.stopped ? t('Stopped by your button') : t('The reply on {{provider}} broke off', { provider: reply.provider || '?' }) + (cut.reason ? ': ' + cut.reason : '');
  return (
    <Stack gap="xs" className={s.cut} data-reply-cut data-stopped={cut.stopped || undefined}>
      <Stack gap="3xs">
        <Text size="sm" fw="var(--mantine-font-weight-medium)">{head}</Text>
        <Text size="xs" c="dimmed" data-cut-steps>
          {cut.steps > 0 ? t('Steps it made: {{count}}.', { count: cut.steps }) : t('It did nothing yet.')}{cut.said ? ' ' + t('Last: “{{said}}”', { said: cut.said }) : ''}
        </Text>
        {!cut.stopped && !cut.reason && reply.error && <Text size="xs" c="dimmed" lineClamp={2} title={reply.error}>{reply.error}</Text>}
      </Stack>
      {(cut.did.length > 0 || (cut.reason && reply.error)) && (
        <Details text={[...(cut.reason && reply.error ? [reply.error, ''] : []), ...cut.did].join('\n')} />
      )}
      {cut.undo.length > 0 && <Left undo={cut.undo} />}
      {cut.retry.length > 0 && (
        <Group gap="xs">
          {cut.retry.map((r) => <ActionButton key={r.label ?? r.verb} act={r} />)}
        </Group>
      )}
    </Stack>
  );
}

// ReplyState tells that the reply to a message of the owner failed, and why, or what a broken one left.
function ReplyState({ reply }: { reply: Reply }) {
  if (reply.cut) return <Broken cut={reply.cut} reply={reply} />;
  return (
    <Group gap="2xs" justify="flex-end">
      <Badge size="xs" color={reply.tone === 'error' ? 'red' : 'gray'} variant="light" data-reply-state={reply.state}>{reply.word}</Badge>
      {reply.error && <Text size="xs" c="dimmed" lineClamp={2}>{reply.error}</Text>}
    </Group>
  );
}

type AnsweredValue = NonNullable<ChatMessage['answered']>[number];

// Answered is a question the reply asked and the owner's answer to it, one folded line that a press opens in full.
function Answered({ a }: { a: AnsweredValue }) {
  const { t } = useTranslation();
  const name = useMasterName();
  const [open, setOpen] = useState(false);
  return (
    <UnstyledButton className={s.answered} onClick={() => setOpen(!open)} aria-expanded={open} title={t('Question from {{name}}', { name })} data-asked>
      <Group gap="2xs" wrap="nowrap" align="flex-start">
        <IconHelpCircle {...glyph('sm')} color="var(--mantine-color-dimmed)" />
        <Text size="xs" c="dimmed" lineClamp={open ? undefined : 1} className={open ? 'deck-pre' : undefined}>
          {a.question}{open ? '\n' : ' · '}<Text span inherit c="var(--mantine-color-text)" fw="var(--mantine-font-weight-bold)" data-answer>{a.answer}</Text>
        </Text>
      </Group>
    </UnstyledButton>
  );
}

// Message is a message of the owner as a bubble with its files, or a line of the master in markdown with its tools and
// the face of Deki.
export const Message = memo(function Message({ m }: { m: ChatMessage }) {
  const { t } = useTranslation();
  const onReply = useContext(Replying);
  const mascot = useMascot();
  // A press shows how the message went, for a phone has no hover; a press on a link or a button, or a selection, does not.
  const [shown, setShown] = useState(false);
  // The picture attached that is open in the viewer of files.
  const [open, setOpen] = useState<number | null>(null);
  const show = (e: MouseEvent) => {
    if (!getSelection()?.toString() && !(e.target as HTMLElement).closest('a, button, img, video')) setShown(!shown);
  };
  if (m.role === 'deck') return m.told ? <Told m={m} told={m.told} /> : null;
  if (m.role === 'owner') {
    // A picture attached shows as its light copy, another file by its name.
    const pictures = (m.files ?? []).filter((f) => f.thumb);
    const files = (m.files ?? []).filter((f) => !f.thumb).map((f) => f.name);
    // The viewer is beside the line, so a press inside it does not reach the line's own.
    return (
      <>
        <Stack gap="3xs" align="flex-end" className={s.ownerLine} data-message="owner" data-message-id={m.id} data-shown={shown || undefined} onClick={show}>
          <div className={s.ownerBubble} data-bubble>
            {m.quote && <Quoted q={m.quote} />}
            {pictures.length > 0 && <Group gap="2xs" mb="xs">{pictures.map((f, i) => (
              <UnstyledButton key={f.id} onClick={() => setOpen(i)} aria-label={f.name} data-attached><Thumb it={f} size="calc(var(--deck-control-sm) * 2)" /></UnstyledButton>
            ))}</Group>}
            {files.length > 0 && <Group gap="2xs" mb="xs">{files.map((f) => <Badge key={f} size="xs" variant="white" data-file-badge leftSection={<IconPaperclip {...glyph('xs')} />}>{f}</Badge>)}</Group>}
            <Text size="sm" className="deck-pre">{m.text}</Text>
          </div>
          <Group gap="2xs" wrap="nowrap" className={s.lineTools} data-line-tools><ReplyTo onReply={() => onReply(m.id)} /><Meta at={m.created_at} /></Group>
          {(m.reply?.tone === 'error' || m.reply?.tone === 'muted') && <ReplyState reply={m.reply} />}
          {m.delete && (
            <Group gap="3xs" data-not-taken>
              <Text size="xs" c="dimmed">{t('not taken yet')}</Text>
              <ActionIconButton act={m.delete} icon={<IconTrash {...glyph('sm')} />} />
            </Group>
          )}
        </Stack>
        {open !== null && <Suspense><Lightbox items={pictures} at={open} onAt={setOpen} /></Suspense>}
        {(m.answered ?? []).map((a, i) => <Answered key={i} a={a} />)}
      </>
    );
  }
  return (
    <div className={s.masterLine} data-message="master" data-message-id={m.id} data-avatar={mascot || undefined} data-shown={shown || undefined} tabIndex={-1} onClick={show}>
      {mascot && <span className={s.avatar}><DekiHead size={control('sm')} /></span>}
      {m.text && <Markdown text={m.text} />}
      {m.block && <Shown b={m.block} />}
      {!!m.files?.length && <div className={s.made} data-message-files><Suspense><Media items={m.files} /></Suspense></div>}
      <Group gap="2xs" className={s.lineTools} data-line-tools>
        <CopyText text={m.text} />
        <ReplyTo onReply={() => onReply(m.id)} />
        <Meta w={m.work} at={m.created_at} />
      </Group>
    </div>
  );
});
