import { useState, type HTMLAttributes } from 'react';
import { ActionIcon, Group, Menu, Stack, Text } from '@mantine/core';
import { IconClock, IconDots, IconHandStop } from '@tabler/icons-react';
import { useTranslation } from 'react-i18next';
import { useClock } from '../hooks/useClock';
import type { Action, ChatValue, Question } from '../lib/catalog.gen';
import { createStore, useStore } from '../lib/store';
import { ActionButton } from './actions/ActionButton';
import { choices } from './actions/ActionInput';
import { Failed } from './actions/Failed';
import { Holding, usePress } from './actions/usePress';
import { actionKeys, useVisibleActions } from './actions/useVisibleActions';
import { Deadline } from './Deadline';
import { Details } from './Details';
import { QuestionPicker } from './QuestionPicker';
import { glyph } from '../theme/scales';

// Ask is what waits for the owner in deck's one shape of it, as deck.asks_list, deck.process_asks_list and the chat give
// it: heading names its kind, count how many asks of one subject it answers, questions those a module's question picks from.
export type Ask = NonNullable<ChatValue['asks']>[number] & { heading?: string; count?: number; in_view?: number; questions?: Question[] | null };

// answered counts the asks the owner's presses answered on this page, for the island's short sign. spec: SCR-041
const answered = createStore(0);
export const said = () => answered.set(answered.get() + 1);
export const useAnswered = () => useStore(answered);

// AskCard is the one card of an ask in the island, Today and the chat: heading, headline, why, mechanics under details,
// a question's choices, its in_view buttons and Details in view, the rest and Later in its menu. spec: SCR-041
export function AskCard({ ask, onGone, className, ...attrs }: { ask: Ask; onGone?: () => void; className?: string }
  & HTMLAttributes<HTMLDivElement>) {
  const { t } = useTranslation();
  const [gone, setGone] = useState(false);
  const asked = ask.questions?.length ? ask.questions : undefined;
  const answer = asked ? ask.actions.find((a) => a.input) : undefined;
  const acts = useVisibleActions(ask.actions.filter((a) => a !== answer));
  if (gone) return null;
  const aside = () => { setGone(true); onGone?.(); };
  // Only an answer counts as said; Later sets the ask aside. spec: SCR-041
  const go = () => { said(); aside(); };
  const later = ask.actions.find((a) => a.role === 'aside');
  const keys = actionKeys(acts);
  const shown = ask.in_view ?? 2;
  const more = acts.slice(shown);
  const detail = more.find((a) => a.verb === 'details');
  const rest = more.filter((a) => a !== detail);
  const details = [ask.change, ask.details].filter(Boolean).join('\n');
  return (
    <Stack gap="xs" className={className} data-ask={ask.id} data-kind={ask.kind} {...attrs}>
      <Group justify="space-between" gap="xs" wrap="nowrap">
        <Group gap="2xs" wrap="nowrap" style={{ color: 'var(--mantine-primary-color-light-color)' }}>
          <IconHandStop {...glyph('sm')} />
          <Text size="xs" fw="var(--mantine-font-weight-bold)" data-heading>{ask.expired ? t('Expired') : ask.heading || t('Your yes is needed')}</Text>
          {(ask.count ?? 0) > 1 && <Text size="xs" fw="var(--mantine-font-weight-bold)" c="dimmed" data-ask-count>×{ask.count}</Text>}
        </Group>
        {ask.expires_at && !ask.expired && <Expires until={ask.expires_at} />}
      </Group>
      <Stack gap="3xs">
        <Text size="sm" fw="var(--mantine-font-weight-medium)" data-headline>{ask.headline || ask.what}</Text>
        {ask.why && <Text size="sm" c="var(--deck-text-2)" className="deck-wrap" data-why>{ask.why}</Text>}
        {ask.waits && <Text size="sm" c="var(--deck-text-2)" className="deck-wrap" data-waits>{ask.waits}</Text>}
      </Stack>
      {details && <Details text={details} />}
      <Holding.Provider value={go}>
        {asked && <QuestionPicker questions={asked} act={answer} />}
        <Group gap="2xs" data-ask-buttons>
          {acts.slice(0, shown).map((a, i) => <ActionButton key={keys[i]} act={a} />)}
          {detail && <ActionButton key={keys[acts.indexOf(detail)]} act={detail} />}
          {(rest.length > 0 || later) && (
            <Menu position="bottom-end" keepMounted closeOnItemClick={false} withinPortal shadow="md">
              <Menu.Target>
                <ActionIcon variant="default" size="sm" aria-label={t('More')} data-ask-more><IconDots {...glyph('sm')} /></ActionIcon>
              </Menu.Target>
              <Menu.Dropdown p="2xs" miw="calc(var(--deck-control-sm) * 6)" data-ask-menu={ask.id}>
                <Stack gap="3xs">
                  {rest.map((a) => <ActionButton key={keys[acts.indexOf(a)]} act={a} inMenu />)}
                  {later && <Holding.Provider value={aside}><Later act={later} /></Holding.Provider>}
                </Stack>
              </Menu.Dropdown>
            </Menu>
          )}
        </Group>
      </Holding.Provider>
    </Stack>
  );
}

// Later is the server's Later of an ask in its menu: a time to pick each, the last the one it takes by default.
function Later({ act }: { act: Action }) {
  const { send, error, clear } = usePress(act);
  return (
    <Failed error={error} onClose={clear}>
      <Stack gap="3xs">
        <Menu.Label data-verb={act.verb}>{act.label}</Menu.Label>
        {choices(act).map((c, i, all) => (
          <Menu.Item key={c.value} leftSection={<IconClock {...glyph('sm')} />} data-later={c.value} data-default={i === all.length - 1 || undefined}
            onClick={() => void send({ [act.input!]: c.value })}>{c.label}</Menu.Item>
        ))}
      </Stack>
    </Failed>
  );
}

// Expires says in words when an ask's term ends: in days from a day on, else the time left.
function Expires({ until }: { until: string }) {
  const { t } = useTranslation();
  const now = useClock(60000);
  const days = Math.floor((Date.parse(until) - now) / 86400000);
  return (
    <Group gap="2xs" wrap="nowrap" data-expires>
      {days >= 1 ? <Text size="xs" c="dimmed">{t('Expires in {{n}} d', { n: days })}</Text>
        : <><Text size="xs" c="dimmed">{t('Expires in')}</Text><Deadline until={until} /></>}
    </Group>
  );
}
