import { useState, type HTMLAttributes } from 'react';
import { Button, Group, Stack, Text } from '@mantine/core';
import { IconHandStop } from '@tabler/icons-react';
import { useTranslation } from 'react-i18next';
import type { ChatValue } from '../lib/catalog.gen';
import { ActionButton } from './actions/ActionButton';
import { Holding } from './actions/undo';
import { Deadline } from './Deadline';
import { Details } from './Details';

// Ask is what waits for the owner in deck's one shape of it, as deck.asks_list, deck.process_asks_list and the chat give it.
export type Ask = NonNullable<ChatValue['asks']>[number];

// AskCard is the one card of an ask in the chat, the press toast and the island: its words, details folded, buttons in
// the server's order; later sets it aside, and it steps aside while a held answer may still be taken back.
export function AskCard({ ask, onLater, onHeld, className, ...attrs }: { ask: Ask; onLater?: () => void; onHeld?: (held: boolean) => void; className?: string }
  & HTMLAttributes<HTMLDivElement>) {
  const { t } = useTranslation();
  const [held, hold] = useState(false);
  const setHeld = (h: boolean) => { hold(h); onHeld?.(h); };
  const [aside, setAside] = useState(false);
  if (held || aside) return null;
  const change = ask.change || (ask.diff ? '' : ask.where);
  const later = ask.actions.find((a) => a.role === 'aside');
  return (
    <Stack gap={8} className={className} data-ask={ask.id} data-kind={ask.kind} {...attrs}>
      <Group justify="space-between" gap="xs" wrap="nowrap">
        <Group gap={6} wrap="nowrap" style={{ color: 'var(--mantine-primary-color-light-color)' }}>
          <IconHandStop size={15} />
          <Text size="xs" fw={700}>{ask.expired ? t('Expired') : t('Your yes is needed')}</Text>
        </Group>
        {ask.expires_at && !ask.expired && <Deadline until={ask.expires_at} />}
      </Group>
      <Stack gap={2}>
        <Text size="sm" fw={650} data-headline>{ask.headline || ask.what}</Text>
        {ask.why && <Text size="sm" c="var(--deck-text-2)" className="deck-wrap" data-why>{ask.why}</Text>}
        {ask.waits && <Text size="sm" c="var(--deck-text-2)" className="deck-wrap" data-waits>{ask.waits}</Text>}
        {change && <Text size="sm" className="deck-pre" data-change>{change}</Text>}
        <Text size="xs" c="dimmed">{[ask.who && t('Asked by {{who}}', { who: ask.who }), ask.project].filter(Boolean).join(' · ')}</Text>
      </Stack>
      {ask.details && <Details text={ask.details} />}
      <Holding.Provider value={setHeld}>
        <Group gap={6}>
          {ask.actions.filter((a) => a !== later).map((a, i) => <ActionButton key={i} act={a} />)}
          {later && (
            <Button size="xs" variant="subtle" color="gray" data-verb={later.verb} onClick={() => (onLater ? onLater() : setAside(true))}>
              {later.label}
            </Button>
          )}
        </Group>
      </Holding.Provider>
    </Stack>
  );
}
