import type { Action } from '../lib/catalog.gen';
import { useEffect, useRef, useState } from 'react';
import { tookVoice, useChatWish } from './chatStore';
import { ActionIcon, Anchor, Badge, Button, CloseButton, Group, Menu, Stack, Text, Textarea, Tooltip } from '@mantine/core';
import { IconArrowUp, IconCornerUpLeft, IconFileMusic, IconMapPin, IconMessagePlus, IconMicrophone, IconMicrophoneFilled, IconPaperclip, IconPlayerStopFilled, IconPlus } from '@tabler/icons-react';
import { useTranslation } from 'react-i18next';
import i18n from '../lib/i18n';
import { onDesktop, usePlace } from '../app/router';
import { entryOf, screenOf } from '../hooks/useMenu';
import { useMenuData } from '../screen/menu';
import s from './chat.module.css';
import type { useAttachments } from '../hooks/useAttachments';
import { useVoice } from './useVoice';
import { Window } from '../ui/Window';
import { glyph } from '../theme/scales';
import { useMasterName } from '../ui/deki/Deki';

// screenWord is a screen that is no place of the menu in the owner's words, such as Process for process.
const screenWord = (screen?: string) => (screen ? i18n.t(screen.charAt(0).toUpperCase() + screen.slice(1).replace(/-/g, ' ')) : '');

// Picture is a picture attached and not sent yet, shown from the device.
function Picture({ file }: { file: File }) {
  const [url, setUrl] = useState<string>();
  useEffect(() => {
    const u = URL.createObjectURL(file);
    setUrl(u);
    return () => URL.revokeObjectURL(u);
  }, [file]);
  return url ? <img src={url} alt={file.name} title={file.name} /> : null;
}

// Quoting is the message, or the part of it, the message being written replies to: its text as the composer shows it.
export type Quoting = { message: number; text: string; part?: string };

// Composer is where the owner writes: the screen the message goes with, the quote, the files, the text, voice and send;
// failed is why the last message was not sent.
export function Composer({ text, setText, files, busy, failed, transcribe, quote, onUnquote, onSend, onNewTopic, onEdit, onWalk }: {
  text: string; setText: (f: (prev: string) => string) => void; files: ReturnType<typeof useAttachments>; busy: boolean; failed?: string; transcribe?: Action;
  quote?: Quoting; onUnquote: () => void;
  onSend: (detached: boolean) => void; onNewTopic: () => void; onEdit: (text: string) => void;
  onWalk: (dir: 1 | -1, text: string) => string | undefined;
}) {
  const { t } = useTranslation();
  const name = useMasterName();
  const route = usePlace();
  const menu = useMenuData();
  // The screen the message goes with, by the titles the owner sees.
  const place = [route.project && (entryOf(menu, route.project)?.title ?? route.project),
    onDesktop(route) ? t('Desktop') : screenOf(menu, route.project, route.screen)?.title ?? screenWord(route.screen)]
    .filter(Boolean).join(' · ') + (route.record ? ` #${route.record}` : '');
  // detached sends the message without the screen the owner is on, so a new topic belongs to no module.
  const [detached, setDetached] = useState(false);
  useEffect(() => setDetached(false), [route.project, route.screen, route.record]);
  const picker = useRef<HTMLInputElement>(null);
  const mic = useRef<HTMLButtonElement>(null);
  const wished = useChatWish().voice;
  useEffect(() => {
    if (!wished) return;
    tookVoice();
    mic.current?.focus();
  }, [wished]);
  const voice = useVoice((heard) => setText((prev) => (prev.trim() ? prev.trimEnd() + ' ' : '') + heard), transcribe);
  const recording = useRef<HTMLInputElement>(null);
  // A reply picked puts the cursor in the field.
  const input = useRef<HTMLTextAreaElement>(null);
  useEffect(() => { if (quote) input.current?.focus(); }, [quote]);
  const send = () => onSend(detached);
  return (
    <div className={s.composer} data-composer data-drop={files.dropping || undefined}
      onDragOver={(e) => { e.preventDefault(); files.setDropping(true); }} onDragLeave={() => files.setDropping(false)}
      onDrop={(e) => { e.preventDefault(); files.setDropping(false); files.attach(e.dataTransfer.files); }}>
      {(route.project || route.screen) && (
        <Group gap="xs">
          {detached ? (
            <Badge size="xs" variant="outline" color="gray" tt="none" maw="100%" className="deck-pointer" onClick={() => setDetached(false)} data-context-off>
              {t('Not about this screen')}
            </Badge>
          ) : (
            <Badge size="xs" variant="light" tt="none" maw="100%" leftSection={<IconMapPin {...glyph('xs')} />} data-context
              rightSection={<CloseButton size="xs" onClick={() => setDetached(true)} aria-label={t('Leave the screen out')} />}>
              {place}
            </Badge>
          )}
        </Group>
      )}
      {quote && (
        <Group gap="xs" wrap="nowrap" className={s.quoting} data-quoting={quote.message}>
          <IconCornerUpLeft {...glyph('sm')} className={s.quotingIcon} />
          <Text size="xs" lineClamp={2} className="deck-grow deck-wrap" data-quoting-text>{quote.text}</Text>
          <CloseButton size="xs" onClick={onUnquote} aria-label={t('Drop the quote')} data-unquote />
        </Group>
      )}
      {files.files.length > 0 && (
        <Group gap="xs" data-attached>
          {files.files.map((f, i) => f.type.startsWith('image/') ? (
            <span key={i} className={s.attachedPicture} data-attached-picture>
              <Picture file={f} />
              <CloseButton size="xs" className={s.unattach} onClick={() => files.remove(i)} aria-label={t('Take the file away')} />
            </span>
          ) : (
            <Badge key={i} size="sm" variant="light" maw="100%" leftSection={<IconPaperclip {...glyph('xs')} />} data-attached-file
              rightSection={<CloseButton size="xs" onClick={() => files.remove(i)} aria-label={t('Take the file away')} />}>{f.name}</Badge>
          ))}
        </Group>
      )}
      {(failed || voice.error) && <Text size="xs" c="red" className="deck-wrap" data-send-failed>{failed || voice.error}</Text>}
      {voice.failed && !voice.hearing && (
        <Group gap="xs" wrap="nowrap" data-voice-failed>
          <Text size="xs" c="red" className="deck-grow" lineClamp={2}>{t('The recording is kept, not turned into text: {{error}}', { error: voice.failed })}</Text>
          <Button size="xs" variant="light" onClick={voice.again} data-voice-again>{t('Recognize again')}</Button>
          <Button size="xs" variant="subtle" color="gray" onClick={voice.discard} data-voice-discard>{t('Discard')}</Button>
        </Group>
      )}
      {voice.recording ? (
        <div className={s.hearing} data-hearing>
          <IconMicrophoneFilled {...glyph('md')} color="var(--mantine-color-red-filled)" />
          <span>{t('Speak — the recording becomes text')}</span>
        </div>
      ) : <Textarea variant="unstyled" autosize minRows={1} maxRows={10} placeholder={t('Message to {{name}}', { name })} value={text} data-chat-input ref={input}
        onChange={(e) => onEdit(e.currentTarget.value)}
        onPaste={(e) => {
          // A copy from an app comes as rich text with a picture of it: the text is what was meant.
          if (!e.clipboardData.files.length || e.clipboardData.types.includes('text/html')) return;
          e.preventDefault();
          files.attach(e.clipboardData.files);
        }}
        onKeyDown={(e) => {
          if (e.key === 'Enter' && !e.shiftKey && !e.nativeEvent.isComposing) { e.preventDefault(); send(); return; }
          if (e.key === 'Escape' && quote) { e.preventDefault(); onUnquote(); return; }
          if ((e.key === 'ArrowUp' || e.key === 'ArrowDown') && !e.shiftKey && !e.altKey && !e.metaKey && !e.ctrlKey) {
            const v = onWalk(e.key === 'ArrowUp' ? 1 : -1, text);
            if (v !== undefined) { e.preventDefault(); onEdit(v); }
          }
        }} />}
      <Group justify="space-between" gap="xs">
        <Menu position="top-start" shadow="md">
          <Menu.Target>
            <ActionIcon variant="subtle" color="gray" size="lg" aria-label={t('Add')} data-composer-add><IconPlus {...glyph('md')} /></ActionIcon>
          </Menu.Target>
          <Menu.Dropdown>
            <Menu.Item leftSection={<IconPaperclip {...glyph('sm')} />} onClick={() => picker.current?.click()} data-attach>{t('Attach files')}</Menu.Item>
            <Menu.Item leftSection={<IconFileMusic {...glyph('sm')} />} onClick={() => recording.current?.click()} data-voice-file>{t('Voice from a file')}</Menu.Item>
            <Menu.Item leftSection={<IconMessagePlus {...glyph('sm')} />} onClick={onNewTopic}>{t('New topic')}</Menu.Item>
          </Menu.Dropdown>
        </Menu>
        <input ref={picker} type="file" multiple hidden onChange={(e) => { files.attach(e.currentTarget.files); e.currentTarget.value = ''; }} data-attach-input />
        <input ref={recording} type="file" accept="audio/*" hidden data-voice-input
          onChange={(e) => { const f = e.currentTarget.files?.[0]; e.currentTarget.value = ''; if (f) void voice.take(f); }} />
        <Window opened={!!voice.noMic} onClose={voice.closeNoMic} width="narrow" title={t('No microphone')} data-no-mic foot={<>
          <Button variant="default" onClick={voice.closeNoMic}>{t('Cancel')}</Button>
          <Button leftSection={<IconFileMusic {...glyph('sm')} />} onClick={() => recording.current?.click()}>{t('Voice from a file')}</Button>
        </>}>
          <Stack gap="sm">
            <Text size="sm">{t('A browser gives a microphone only to a page on https or on the same machine, and deck is open on http over the network.')}</Text>
            {voice.noMic?.https
              ? <Anchor href={voice.noMic.https} size="sm" data-no-mic-https>{t('Open deck on https: {{url}}', { url: voice.noMic.https })}</Anchor>
              : <Text size="sm" c="dimmed">{t("Put https before deck (DECK_DOMAIN in .env of deck's compose, or tailscale serve), start it with -public and that address and open it, or upload a recording as a file.")}</Text>}
          </Stack>
        </Window>
        <Group gap="xs">
          {voice.recording ? (
            <Button size="xs" color="red" leftSection={<IconPlayerStopFilled {...glyph('xs')} />} onClick={voice.hear} data-mic-stop>{t('Stop · {{s}} s', { s: voice.recording - 1 })}</Button>
          ) : (
            <Tooltip label={t('Speak')}>
              <ActionIcon variant="subtle" color="gray" size="lg" loading={voice.hearing} onClick={() => void voice.listen()} aria-label={t('Speak')} data-mic ref={mic}><IconMicrophone {...glyph('md')} /></ActionIcon>
            </Tooltip>
          )}
          <ActionIcon size="lg" variant="filled" loading={busy} disabled={!text.trim()} onClick={send} aria-label={t('Send')} data-chat-send>
            <IconArrowUp {...glyph('md')} />
          </ActionIcon>
        </Group>
      </Group>
    </div>
  );
}
