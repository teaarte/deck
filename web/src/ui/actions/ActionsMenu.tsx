import { useId, type ReactNode } from 'react';
import { ActionIcon, Button, Menu, Stack } from '@mantine/core';
import { IconChevronDown, IconDots } from '@tabler/icons-react';
import { useTranslation } from 'react-i18next';
import type { Action } from '../../lib/catalog.gen';
import { ActionButton, actionIcon, type Marks } from './ActionButton';
import { Failed } from './Failed';
import { usePress } from './usePress';
import { actionKeys, useVisibleActions } from './useVisibleActions';
import { glyph } from '../../theme/scales';

// MenuAction is a button of a screen as an item of a menu: busy while its press goes, why it failed beside it, and
// onDone once it went, as the menu that holds it closes then.
export function MenuAction({ act, onDone, marks }: { act: Action; onDone?: () => void; marks?: Marks }) {
  const { busy, label, send, error, clear } = usePress(act);
  return (
    <Failed error={error} onClose={clear}>
      <Menu.Item closeMenuOnClick={false} disabled={busy} leftSection={actionIcon(act)} color={act.tone === 'danger' ? 'red' : undefined}
        data-verb={act.verb} {...marks} onClick={() => void send().then((r) => { if (r && !r.error) onDone?.(); })}>{label}</Menu.Item>
    </Failed>
  );
}

// ActionsMenu is one button that opens buttons in a menu: a label with its icon, or dots without one.
export function ActionsMenu({ actions, label, icon }: { actions?: Action[]; label?: string; icon?: ReactNode }) {
  const { t } = useTranslation();
  const id = useId();
  const shown = useVisibleActions(actions);
  if (!shown.length) return null;
  const keys = actionKeys(shown);
  return (
    <Menu position="bottom-end" keepMounted closeOnItemClick={false} withinPortal shadow="md">
      <Menu.Target>
        {label ? (
          <Button variant="default" leftSection={icon} rightSection={<IconChevronDown {...glyph('sm')} />} data-more={id} data-menu>{label}</Button>
        ) : (
          <ActionIcon variant="subtle" color="gray" aria-label={t('More')} data-more={id} data-menu><IconDots {...glyph('md')} /></ActionIcon>
        )}
      </Menu.Target>
      <Menu.Dropdown p="2xs" miw="calc(var(--deck-control-sm) * 6)" data-more-menu={id}>
        <Stack gap="3xs">{shown.map((a, i) => <ActionButton key={keys[i]} act={a} inMenu />)}</Stack>
      </Menu.Dropdown>
    </Menu>
  );
}
