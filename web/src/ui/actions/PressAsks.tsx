import { useEffect } from 'react';
import { Group, Paper, Portal, Stack, Text } from '@mantine/core';
import { useTranslation } from 'react-i18next';
import { AskCard } from '../AskCard';
import { dropAsk, followAsks, usePressAsks } from './pressStore';
import s from './PressAsks.module.css';

// PressAsks is the card at the foot of the screen with a call the run of a press waits to make, the one card of an ask:
// its buttons answer it, later leaves it in the cockpit; the screen under it stays pressable.
export function PressAsks() {
  const { t } = useTranslation();
  const asks = usePressAsks();
  const a = asks[0];
  const shown = !!a;
  useEffect(() => (shown ? followAsks() : undefined), [shown]);
  if (!a) return null;
  return (
    <Portal>
      <Paper key={a.id} className={s.card} p="md" shadow="xl" withBorder role="dialog" aria-label={t('Your yes is needed')} data-press-ask={a.id} data-toast>
        <Stack gap="xs">
          {asks.length > 1 && <Group justify="flex-end"><Text size="xs" c="dimmed">1 / {asks.length}</Text></Group>}
          <AskCard ask={a} onLater={() => dropAsk(a.id)} />
        </Stack>
      </Paper>
    </Portal>
  );
}
