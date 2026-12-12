import { useId } from 'react';
import { ActionIcon, Group, Menu, Stack } from '@mantine/core';
import { IconDots } from '@tabler/icons-react';
import { useTranslation } from 'react-i18next';
import type { Action } from '../../lib/catalog.gen';
import { ActionButton } from './ActionButton';
import { actionKeys, useVisibleActions } from './useVisibleActions';
import { glyph } from '../../theme/scales';

// Actions are the buttons of an item, the primary first; past max the rest wait in a menu, past the first with lead.
// quiet, for every item of a block but its first, keeps a primary light: one accent on a screen.
export function Actions({ actions, max = 3, quiet, lead }: { actions?: Action[]; max?: number; quiet?: boolean; lead?: boolean }) {
  const { t } = useTranslation();
  const more = useId();
  const shown = useVisibleActions(actions);
  if (!shown.length) return null;
  const sorted = [...shown.filter((a) => a.primary), ...shown.filter((a) => !a.primary)];
  const cut = lead ? 1 : sorted.length > max ? max - 1 : sorted.length;
  const rest = sorted.slice(cut);
  const keys = actionKeys(sorted);
  return (
    <Group gap="2xs" wrap="wrap" data-actions>
      {sorted.slice(0, cut).map((a, i) => <ActionButton key={keys[i]} act={a} quiet={quiet} />)}
      {rest.length > 0 && (
        <Menu position="bottom-end" keepMounted closeOnItemClick={false} withinPortal shadow="md">
          <Menu.Target>
            <ActionIcon variant="default" size="sm" aria-label={t('More')} data-more={more}><IconDots {...glyph('sm')} /></ActionIcon>
          </Menu.Target>
          <Menu.Dropdown p="2xs" miw="calc(var(--deck-control-sm) * 6)" data-more-menu={more}>
            <Stack gap="3xs">
              {rest.map((a, i) => <ActionButton key={keys[cut + i]} act={a} inMenu />)}
            </Stack>
          </Menu.Dropdown>
        </Menu>
      )}
    </Group>
  );
}
