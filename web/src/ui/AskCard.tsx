import { useState, type HTMLAttributes } from 'react';
import { ActionIcon, Group, Menu, Stack, Text } from '@mantine/core';
import { IconClock, IconDots, IconHandStop } from '@tabler/icons-react';
import { useTranslation } from 'react-i18next';
import { useClock } from '../hooks/useClock';
import type { ChatValue } from '../lib/catalog.gen';
import { ActionButton } from './actions/ActionButton';
import { Failed } from './actions/Failed';
import { askLater, LATER } from './actions/pressStore';
import { Holding } from './actions/usePress';
import { actionKeys, useVisibleActions } from './actions/useVisibleActions';
import { Deadline } from './Deadline';
import { Details } from './Details';

// Ask is what waits for the owner in deck's one shape of it, as deck.asks_list, deck.process_asks_list and the chat give
// it: heading names its kind, count how many asks of one subject it answers.
export type Ask = NonNullable<ChatValue['asks']>[number] & { heading?: string; count?: number };

// WHEN are the words of the times Later offers, in the order of LATER; the last is the one it takes by default.
const WHEN = ['In an hour', 'This evening', 'Tomorrow morning'];

// AskCard is the one card of an ask in the island and the chat: heading, headline, why, mechanics under details, two
// buttons in view, the rest and Later (set aside on the server) in its menu; onGone tells it went. spec: SCR-041
export function AskCard({ ask, onGone, className, ...attrs }: { ask: Ask; onGone?: () => void; className?: string }
  & HTMLAttributes<HTMLDivElement>) {
  const { t } = useTranslation();
  const [gone, setGone] = useState(false);
  const [error, setError] = useState('');
  const acts = useVisibleActions(ask.actions);
  if (gone) return null;
  const go = () => { setGone(true); onGone?.(); };
  const later = ask.actions.find((a) => a.role === 'aside');
  const keys = actionKeys(acts);
  const rest = acts.slice(2);
  const details = [ask.change, ask.details].filter(Boolean).join('\n');
  const aside = async (i: number) => {
    const failed = await askLater(ask.id, LATER[i]);
    setError(failed);
    if (!failed) go();
  };
  return (
    <Stack gap={8} className={className} data-ask={ask.id} data-kind={ask.kind} {...attrs}>
      <Group justify="space-between" gap="xs" wrap="nowrap">
        <Group gap={6} wrap="nowrap" style={{ color: 'var(--mantine-primary-color-light-color)' }}>
          <IconHandStop size={15} />
          <Text size="xs" fw={700} data-heading>{ask.expired ? t('Expired') : ask.heading || t('Your yes is needed')}</Text>
          {(ask.count ?? 0) > 1 && <Text size="xs" fw={700} c="dimmed" data-ask-count>×{ask.count}</Text>}
        </Group>
        {ask.expires_at && !ask.expired && <Expires until={ask.expires_at} />}
      </Group>
      <Stack gap={2}>
        <Text size="sm" fw={650} data-headline>{ask.headline || ask.what}</Text>
        {ask.why && <Text size="sm" c="var(--deck-text-2)" className="deck-wrap" data-why>{ask.why}</Text>}
        {ask.waits && <Text size="sm" c="var(--deck-text-2)" className="deck-wrap" data-waits>{ask.waits}</Text>}
      </Stack>
      {details && <Details text={details} />}
      <Holding.Provider value={go}>
        <Failed error={error} onClose={() => setError('')}>
          <Group gap={6} data-ask-buttons>
            {acts.slice(0, 2).map((a, i) => <ActionButton key={keys[i]} act={a} />)}
            {(rest.length > 0 || later) && (
              <Menu position="bottom-end" keepMounted closeOnItemClick={false} withinPortal shadow="md">
                <Menu.Target>
                  <ActionIcon variant="default" size={30} aria-label={t('More')} data-ask-more><IconDots size={16} /></ActionIcon>
                </Menu.Target>
                <Menu.Dropdown p={4} miw={200} data-ask-menu={ask.id}>
                  <Stack gap={2}>
                    {rest.map((a, i) => <ActionButton key={keys[2 + i]} act={a} inMenu />)}
                    {later && <Menu.Label data-verb={later.verb}>{later.label}</Menu.Label>}
                    {later && LATER.map((until, i) => (
                      <Menu.Item key={until} leftSection={<IconClock size={14} />} data-later={until} data-default={i === LATER.length - 1 || undefined}
                        onClick={() => void aside(i)}>{t(WHEN[i])}</Menu.Item>
                    ))}
                  </Stack>
                </Menu.Dropdown>
              </Menu>
            )}
          </Group>
        </Failed>
      </Holding.Provider>
    </Stack>
  );
}

// Expires says in words when an ask's term ends: in days from a day on, else the time left.
function Expires({ until }: { until: string }) {
  const { t } = useTranslation();
  const now = useClock(60000);
  const days = Math.floor((Date.parse(until) - now) / 86400000);
  return (
    <Group gap={4} wrap="nowrap" data-expires>
      {days >= 1 ? <Text size="xs" c="dimmed">{t('Expires in {{n}} d', { n: days })}</Text>
        : <><Text size="xs" c="dimmed">{t('Expires in')}</Text><Deadline until={until} /></>}
    </Group>
  );
}
