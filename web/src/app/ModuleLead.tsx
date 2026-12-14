import { Anchor, Button, Group, Text } from '@mantine/core';
import { IconActivity, IconAlertTriangle, IconClockHour4, IconSparkles } from '@tabler/icons-react';
import { useTranslation } from 'react-i18next';
import { openTopic } from '../chat/chatStore';
import type { MenuEntry } from '../hooks/useMenu';
import { formatted } from '../lib/format';
import { useMenuOf } from '../screen/menu';
import { NavStatus } from './NavStatus';
import { href, opens } from './router';
import s from './shell.module.css';
import { glyph } from '../theme/scales';

// ModuleLead is the line of a module's screen: what it does now, how its runs fail, which opens its Health, what runs
// next by its schedule, what waits and fails, and the button that gives it a task in a new topic. spec: SCR-025, SCR-030
export function ModuleLead({ entry }: { entry: MenuEntry }) {
  const { t } = useTranslation();
  const master = useMenuOf((m) => m.master?.project);
  const state = { ...entry, running: entry.doing ? 0 : entry.running };
  const health = { project: entry.project, screen: 'settings', params: { tab: 'Health' } };
  return (
    <Group gap="md" wrap="wrap" miw={0} c="dimmed" className={s.lead} data-module-lead>
        {entry.doing && (
          <Group gap="xs" wrap="nowrap" data-doing>
            <IconActivity {...glyph('sm')} className={s.leadIcon} data-tone="ok" aria-hidden />
            <Text size="sm" c="inherit">{t('Now: {{what}}', { what: entry.doing })}</Text>
          </Group>
        )}
        <NavStatus m={state} words />
        {entry.fails && entry.project && (
          <Anchor href={href(health)} onClick={() => opens(health)} underline="hover" c="red.7" data-fails={entry.fails.times}>
            <Group gap="xs" wrap="nowrap">
              <IconAlertTriangle {...glyph('sm')} aria-hidden />
              <Text size="sm" fw="var(--mantine-font-weight-medium)" c="inherit">{entry.fails.times > 1
                ? t('{{what}} failed {{n}} times', { what: entry.fails.title, n: entry.fails.times })
                : t('{{what}} failed', { what: entry.fails.title })}</Text>
            </Group>
          </Anchor>
        )}
        {entry.next && (
          <Group gap="xs" wrap="nowrap" data-next>
            <IconClockHour4 {...glyph('sm')} aria-hidden />
            <Text size="sm" c="inherit">{t('Next: {{what}} {{when}}', { what: entry.next.title, when: formatted(entry.next.at, { format: 'relative' }) })}</Text>
          </Group>
        )}
        {entry.project && entry.project !== master && (
          <Button variant="default" size="xs" ml="auto" leftSection={<IconSparkles {...glyph('sm')} />}
            onClick={() => openTopic('new')} data-module-task>
            {t('Give {{name}} a task', { name: entry.title })}
          </Button>
        )}
    </Group>
  );
}
