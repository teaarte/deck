import type { ReactNode } from 'react';
import { ActionIcon, Anchor, Badge, CopyButton, Text, Tooltip } from '@mantine/core';
import { IconAlertCircle, IconAlertTriangle, IconCheck, IconCopy } from '@tabler/icons-react';
import { useTranslation } from 'react-i18next';
import { formatted, show, tagColor, toneColor, type Shown } from '../lib/format';
import { useClock } from '../hooks/useClock';
import s_ from './value.module.css';
import { Logo } from './logo/Logo';
import { glyph } from '../theme/scales';

// Copied is a text with a button that copies it, shown on hover or a tap.
function Copied({ text }: { text: string }) {
  const { t } = useTranslation();
  return (
    <span className={s_.copy} tabIndex={-1} data-format="copy">
      {text}
      <CopyButton value={text}>{({ copied, copy }) => (
        <Tooltip label={copied ? t('Copied') : t('Copy')}>
          <ActionIcon className={s_.copyButton} variant="subtle" color="gray" size="xs" aria-label={t('Copy')}
            onClick={(e) => { e.stopPropagation(); copy(); }}>
            {copied ? <IconCheck {...glyph('xs')} /> : <IconCopy {...glyph('xs')} />}
          </ActionIcon>
        </Tooltip>
      )}</CopyButton>
    </span>
  );
}

// TONED are the marks of a tag by its tone, so a state is not color alone.
const TONED: Record<string, typeof IconCheck> = { ok: IconCheck, warn: IconAlertTriangle, error: IconAlertCircle };

// Value shows a value by its format: a link opens, a tag is a badge by its tone or text with its hint on hover or a
// tap, a relative time ages by the minute, a copy has a button that copies it.
export function Value({ v, s, tone, hint }: { v: unknown; s: Shown; tone?: string | null; hint?: string | null }): ReactNode {
  useClock(60000, s.format === 'relative');
  const color = toneColor(tone);
  if (s.format === 'link' && typeof v === 'string' && /^https?:\/\//.test(v)) {
    return <Anchor href={v} target="_blank" rel="noopener noreferrer" size="sm" c={color}>{v}</Anchor>;
  }
  if (s.format === 'tag' && Array.isArray(v)) {
    return <>{v.map((x, i) => <Value key={i} v={x} s={s} tone={tone} />)}</>;
  }
  if (s.format === 'tag' && v !== null && v !== undefined && v !== '') {
    const Mark = tone ? TONED[tone] : undefined;
    const badge = <Badge variant="light" color={color === 'dimmed' ? 'gray' : color ?? tagColor(v)} data-format="tag" data-tone={tone ?? undefined} miw="max-content" data-hint={hint ? true : undefined}
      leftSection={Mark ? <Mark {...glyph('xs')} /> : undefined}>{show(v)}</Badge>;
    if (!hint) return badge;
    return <Tooltip label={hint.length > 280 ? hint.slice(0, 280) + '…' : hint} multiline maw="calc(var(--deck-control-sm) * 11)" withArrow events={{ hover: true, focus: true, touch: true }}>{badge}</Tooltip>;
  }
  const text = formatted(v, s);
  if (s.format === 'logo' && text !== '') return <span className={s_.logo} data-format="logo"><Logo names={text} size="sm" />{text}</span>;
  if (s.format === 'copy' && text !== '') return <Copied text={text} />;
  if (!s.format && !color) return text;
  return (
    <Text span inherit c={color} data-format={s.format} data-tone={tone ?? undefined} title={s.format === 'relative' ? show(v) : undefined}>{text}</Text>
  );
}
