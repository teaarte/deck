import { ActionIcon, Group, Tooltip } from '@mantine/core';
import { IconArrowLeft } from '@tabler/icons-react';
import { useTranslation } from 'react-i18next';
import s from './shell.module.css';
import { back, backOut, go, useCanGoBack, useOpened, useParam, usePlace } from './router';
import { glyph } from '../theme/scales';
import type { MenuEntry } from '../hooks/useMenu';

// useFolder is the folder opened deeper in Files, deck's or a module's tab of its settings; a param path of another
// screen is none.
export function useFolder(): string {
  const route = usePlace();
  const path = useParam('path');
  const tab = useParam('tab');
  const files = route.project ? route.screen === 'settings' && tab === 'Files' : route.screen === 'files';
  return files && !route.record ? path ?? '' : '';
}

// BackButton leads back from a record, a deeper folder or a screen opened from another; with a module's entry, as on
// a phone, from a module's Files or Settings to its first screen too. spec: SCR-014, DSCR-015
export function BackButton({ entry }: { entry?: MenuEntry }) {
  const { t } = useTranslation();
  const route = usePlace();
  const path = useFolder();
  const tab = useParam('tab');
  const trail = useCanGoBack();
  const opened = useOpened() && (!route.project || !!entry);
  const first = entry?.screens[0]?.name ?? entry?.open?.name;
  const extra = !!first && (entry?.extra ?? []).some((x) => x.name === route.screen);
  if (!route.record && !path && !opened && !extra) return null;
  const up = path ? path.split('/').slice(0, -1).join('/') : '';
  const press = () => {
    if (route.record || path) return trail ? back() : go({ project: route.project, screen: route.screen, params: tab || up ? { ...(tab && { tab }), ...(up && { path: up }) } : undefined });
    if (opened) return backOut();
    go({ project: entry!.project, screen: first! });
  };
  return (
    <Tooltip label={t('Back')}>
      <ActionIcon variant="default" size="md" onClick={press} aria-label={t('Back')} data-back>
        <IconArrowLeft {...glyph('md')} />
      </ActionIcon>
    </Tooltip>
  );
}

// Toolbar is the head of a screen on a wide screen: the way back from a record or a folder, under the band the island floats in.
export function Toolbar() {
  return (
    <div className={s.toolbar} data-toolbar>
      <Group gap="xs" wrap="nowrap" miw={0}>
        <BackButton />
      </Group>
    </div>
  );
}
