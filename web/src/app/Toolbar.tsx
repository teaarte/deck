import { ActionIcon, Group, Tooltip } from '@mantine/core';
import { IconArrowLeft } from '@tabler/icons-react';
import { useTranslation } from 'react-i18next';
import s from './shell.module.css';
import { back, go, useCanGoBack, useRoute } from './router';

// BackButton leads from an open record back to its screen.
export function BackButton() {
  const { t } = useTranslation();
  const route = useRoute();
  const trail = useCanGoBack();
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

// Toolbar is the head of a screen on a wide screen: the way back from a record, under the band the island floats in.
export function Toolbar() {
  return (
    <div className={s.toolbar} data-toolbar>
      <Group gap="xs" wrap="nowrap" miw={0}>
        <BackButton />
      </Group>
    </div>
  );
}
