import type { ReactNode } from 'react';
import { ActionIcon, Group, Tooltip } from '@mantine/core';
import { IconArrowLeft, IconLayoutGrid } from '@tabler/icons-react';
import { useTranslation } from 'react-i18next';
import { usePhone } from '../hooks/usePhone';
import s from './shell.module.css';
import { back, go, href, useCanGoBack, useRoute } from './router';

// BackButton leads from an open record back to its screen; on a phone, from a module's screen to the tiles.
export function BackButton() {
  const { t } = useTranslation();
  const route = useRoute();
  const trail = useCanGoBack();
  const phone = usePhone();
  if (!route.record && phone && route.project) {
    return (
      <ActionIcon component="a" href={href({ screen: 'apps' })} variant="default" size="lg" aria-label={t('Back')} data-module-back>
        <IconArrowLeft size={18} />
      </ActionIcon>
    );
  }
  if (!route.record) return null;
  return (
    <Tooltip label={t('Back')}>
      <ActionIcon variant="default" size="lg" onClick={() => (trail ? back() : go({ project: route.project, screen: route.screen }))}
        aria-label={t('Back')} data-back>
        <IconArrowLeft size={18} />
      </ActionIcon>
    </Tooltip>
  );
}

// Home is the way to the tiles of deck from any other screen.
function Home() {
  const { t } = useTranslation();
  const route = useRoute();
  if (!route.project && route.screen === 'apps') return null;
  return (
    <Tooltip label={t('Modules')}>
      <ActionIcon component="a" href={href({ screen: 'apps' })} variant="default" size={40} aria-label={t('Modules')} data-apps-home>
        <IconLayoutGrid size={18} />
      </ActionIcon>
    </Tooltip>
  );
}

// Toolbar is the head of a screen on a wide screen: the way to the tiles and back from a record, and the island.
export function Toolbar({ master }: { master: ReactNode }) {
  return (
    <div className={s.toolbar} data-toolbar>
      <Group gap="xs" wrap="nowrap" miw={0}>
        <Home />
        <BackButton />
      </Group>
      {master}
    </div>
  );
}
