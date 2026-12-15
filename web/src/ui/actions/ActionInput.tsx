import { useRef, useState } from 'react';
import { ActionIcon, Badge, Button, CloseButton, Group, Select, Stack, TextInput } from '@mantine/core';
import { IconPaperclip, IconSend } from '@tabler/icons-react';
import { useTranslation } from 'react-i18next';
import type { Action } from '../../lib/catalog.gen';
import { Mark, OptionLine, grouped, type Facts } from '../OptionLine';
import { useAttachments } from '../../hooks/useAttachments';
import { glyph } from '../../theme/scales';
import { Failed } from './Failed';

// choices are the options of a button for a select: each value with its label in the owner's language.
export const choices = (act: Action) => (act.options ?? []).map((value, i) => ({ value, label: act.labels?.[i] ?? value }));

// choiceData are the choices under the heading of their group, when the button gives the groups.
export const choiceData = (act: Action) => grouped(choices(act), (o) => act.groups?.[act.options!.indexOf(o.value)]);

// factsOf are the mark, note and group of each option of a button by its value, when the button gives them.
export function factsOf(act: Action): Map<string, Facts> {
  return new Map((act.options ?? []).map((o, i) => [o, { logo: act.logos?.[i] || undefined, note: act.notes?.[i] || undefined, via: act.groups?.[i] || undefined }]));
}

// HINTS are the words of the field a button asks for, by its param.
const HINTS: Record<string, string> = { answer: 'Your answer', reason: 'Why not', remark: 'What to change', text: 'Your message' };

// ActionInput takes the one value a button asks for, typed or picked under label, from the value its params give;
// with attach, files of that project go with a typed one, which empties once onSend says it went.
export function ActionInput({ act, busy, onSend, onCancel, attach, label }: {
  act: Action; busy: boolean; onSend: (text: string, files?: string[]) => Promise<boolean> | void; onCancel?: () => void; attach?: string; label?: string;
}) {
  const { t } = useTranslation();
  const start = act.input ? (act.params as Record<string, unknown> | undefined)?.[act.input] : undefined;
  const [text, setText] = useState(typeof start === 'string' && (!act.options || act.options.includes(start)) ? start : '');
  const [failed, setFailed] = useState('');
  const files = useAttachments(() => setFailed(''), attach);
  const pick = useRef<HTMLInputElement>(null);
  const facts = factsOf(act);
  const hint = act.chat && act.label ? act.label : act.input && HINTS[act.input] ? t(HINTS[act.input]) : '';
  // A message that resumes may go with nothing: a process that failed goes on where it stopped.
  const go = async () => {
    if (!text.trim() && !files.files.length && act.role !== 'resumes') return;
    let ids: string[] | undefined;
    try {
      ids = await files.ids();
    } catch (e) {
      setFailed((e as Error).message);
      return;
    }
    if (await onSend(text, ids?.length ? ids : undefined)) {
      setText('');
      files.clear();
    }
  };
  if (act.options) {
    return (
      <Group gap="xs" wrap="nowrap" align="flex-end">
        {/* A pick sends at once. */}
        <Select size="xs" autoFocus placeholder={hint} label={label} data={choiceData(act)} value={text || null} allowDeselect={false}
          leftSection={text ? <Mark facts={facts.get(text)} /> : undefined} comboboxProps={{ width: 'max-content' }}
          renderOption={({ option }) => <OptionLine label={option.label} facts={facts.get(option.value)} />}
          onChange={(v) => { if (v && v !== text) { setText(v); void onSend(v); } }} data-options />
        {onCancel && <Button size="xs" variant="subtle" onClick={onCancel}>{t('Cancel')}</Button>}
      </Group>
    );
  }
  return (
    <Failed error={failed} onClose={() => setFailed('')}>
      <Stack gap="xs">
        <Group gap="xs" wrap="nowrap">
          {/* A box a press opens takes the focus; one standing under a log does not. */}
          <TextInput size="xs" flex={1} autoFocus={!!onCancel} placeholder={hint} value={text} onChange={(e) => setText(e.currentTarget.value)} data-action-text
            onKeyDown={(e) => { if (e.key === 'Enter' && !e.shiftKey) { e.preventDefault(); void go(); } }}
            leftSection={attach ? <ActionIcon variant="subtle" color="gray" onClick={() => pick.current?.click()} aria-label={t('Attach files')} data-action-attach><IconPaperclip {...glyph('sm')} /></ActionIcon> : undefined}
            rightSection={<ActionIcon variant="subtle" loading={busy} onClick={() => void go()} aria-label={t('Send')}><IconSend {...glyph('sm')} /></ActionIcon>} />
          {onCancel && <Button size="xs" variant="subtle" onClick={onCancel}>{t('Cancel')}</Button>}
        </Group>
        {attach && <input ref={pick} type="file" multiple hidden onChange={(e) => { files.attach(e.currentTarget.files); e.currentTarget.value = ''; }} />}
        {files.files.length > 0 && (
          <Group gap="xs" data-action-files>
            {files.files.map((f, i) => (
              <Badge key={i} variant="light" color="gray" tt="none" rightSection={<CloseButton size="xs" onClick={() => files.remove(i)} aria-label={t('Remove')} />}>{f.name}</Badge>
            ))}
          </Group>
        )}
      </Stack>
    </Failed>
  );
}
