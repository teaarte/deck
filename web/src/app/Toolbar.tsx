import { ActionIcon, Group, Tooltip } from '@mantine/core';
import { IconArrowLeft } from '@tabler/icons-react';
import { useTranslation } from 'react-i18next';
import s from './shell.module.css';
import { back, backOut, go, useCanGoBack, useOpened, useParam, usePlace } from './router';
import { glyph } from '../theme/scales';

// useFolder is the folder opened deeper in Files, deck's or a module's; a param path of another screen is none.
export function useFolder(): string {
  const route = usePlace();
  const path = useParam('path');
  const files = route.project ? route.screen === 'documents' : route.screen === 'files';
  return files && !route.record ? path ?? '' : '';
}

// BackButton leads from an open record back to its screen, from a folder opened deeper one step up, and from deck's
// screen opened from another back to it, or back to where the owner came from. spec: SCR-014, DSCR-015
export function BackButton() {
  const { t } = useTranslation();
  const route = usePlace();
  const path = useFolder();
  const trail = useCanGoBack();
  const opened = useOpened() && !route.project;
  if (!route.record && !path && !opened) return null;
  const up = path ? path.split('/').slice(0, -1).join('/') : '';
  return (
    <Tooltip label={t('Back')}>
      <ActionIcon variant="default" size="md"
        onClick={() => (!route.record && !path ? backOut() : trail ? back() : go({ project: route.project, screen: route.screen, params: up ? { path: up } : undefined }))}
        aria-label={t('Back')} data-back>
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
