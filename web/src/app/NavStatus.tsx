import { Badge, Group, Text, Tooltip } from '@mantine/core';
import type { ReactNode } from 'react';
import { IconActivity, IconAlertCircleFilled, IconHandFinger } from '@tabler/icons-react';
import { useTranslation } from 'react-i18next';
import type { TFunction } from 'i18next';
import type { MenuEntry } from '../hooks/useMenu';
import { glyph } from '../theme/scales';

// failsLine says how a module's runs fail: what failed, and how many times when more than once.
export const failsLine = (t: TFunction, fails: NonNullable<MenuEntry['fails']>) => fails.times > 1
  ? t('{{what}} failed {{count}} times', { what: fails.title, count: fails.times })
  : t('{{what}} failed', { what: fails.title });

// NavStatus shows what a project is busy with: failing health, questions to the owner, running processes; each an icon
// with its word, said beside it with words or in a hint without.
export function NavStatus({ m, words }: { m: MenuEntry; words?: boolean }) {
  const { t } = useTranslation();
  const errors = t('Failing checks: {{n}}', { n: m.errors });
  const asks = t('Waiting for you: {{n}}', { n: m.asks });
  const running = t('Running: {{n}}', { n: m.running });
  const said = (icon: ReactNode, label: string) => words
    ? <Group gap="2xs" wrap="nowrap">{icon}<Text size="sm" fw="var(--mantine-font-weight-medium)" c="inherit">{label}</Text></Group>
    : <Tooltip label={label}>{icon}</Tooltip>;
  if (!m.errors && !m.asks && !m.running) return null;
  return (
    <Group gap={words ? 'sm' : '2xs'} wrap={words ? 'wrap' : 'nowrap'} data-status>
      {!!m.errors && said(<IconAlertCircleFilled {...glyph('sm')} color="var(--mantine-color-red-6)" role="img" aria-label={errors} data-errors={m.errors} className="deck-fixed" />, errors)}
      {!!m.asks && said(words ? <IconHandFinger style={{ ...glyph('sm').style, flex: 'none' }} color="var(--mantine-color-orange-7)" role="img" aria-label={asks} data-asks={m.asks} /> : <Badge size="sm" circle color="orange" variant="light" aria-label={asks} data-asks={m.asks}>{m.asks}</Badge>, asks)}
      {!!m.running && said(<IconActivity {...glyph('sm')} color="var(--mantine-color-green-7)" role="img" aria-label={running} data-running={m.running} className="deck-fixed" />, running)}
    </Group>
  );
}
