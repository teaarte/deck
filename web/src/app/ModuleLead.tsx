import { Group, Text } from '@mantine/core';
import { IconActivity, IconAlertTriangle, IconClockHour4 } from '@tabler/icons-react';
import { useTranslation } from 'react-i18next';
import type { MenuEntry } from '../hooks/useMenu';
import { formatted } from '../lib/format';
import { NavStatus } from './NavStatus';
import s from './shell.module.css';
import { glyph } from '../theme/scales';

// ModuleLead is the line of a module's screen: what it does now, how its runs fail and what runs next by its schedule,
// what waits and fails; a new task goes to Deki by its button, which knows the screen. spec: SCR-025
export function ModuleLead({ entry }: { entry: MenuEntry }) {
  const { t } = useTranslation();
  const state = { ...entry, running: entry.doing ? 0 : entry.running };
  return (
    <Group gap="md" wrap="wrap" miw={0} c="dimmed" className={s.lead} data-module-lead>
        {entry.doing && (
          <Group gap="xs" wrap="nowrap" data-doing>
            <IconActivity {...glyph('sm')} className={s.leadIcon} data-tone="ok" aria-hidden />
            <Text size="sm" c="inherit">{t('Now: {{what}}', { what: entry.doing })}</Text>
          </Group>
        )}
        <NavStatus m={state} words />
        {entry.fails && (
          <Group gap="xs" wrap="nowrap" c="red.7" data-fails={entry.fails.times}>
            <IconAlertTriangle {...glyph('sm')} aria-hidden />
            <Text size="sm" fw="var(--mantine-font-weight-medium)" c="inherit">{entry.fails.times > 1
              ? t('{{what}} failed {{n}} times', { what: entry.fails.title, n: entry.fails.times })
              : t('{{what}} failed', { what: entry.fails.title })}</Text>
          </Group>
        )}
        {entry.next && (
          <Group gap="xs" wrap="nowrap" data-next>
            <IconClockHour4 {...glyph('sm')} aria-hidden />
            <Text size="sm" c="inherit">{t('Next: {{what}} {{when}}', { what: entry.next.title, when: formatted(entry.next.at, { format: 'relative' }) })}</Text>
          </Group>
        )}
    </Group>
  );
}
