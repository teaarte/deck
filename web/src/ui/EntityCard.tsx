import { useId, useState, type KeyboardEvent, type MouseEvent, type ReactNode } from 'react';
import { ActionIcon, Button, Group, Menu, Stack, Text } from '@mantine/core';
import { IconDots } from '@tabler/icons-react';
import { useTranslation } from 'react-i18next';
import type { Action } from '../lib/catalog.gen';
import type { Item } from '../blocks/list';
import s from '../blocks/list.module.css';
import { show } from '../lib/format';
import { useBlockContext } from '../screen/press';
import { glyph } from '../theme/scales';
import { ActionButton, actionIcon } from './actions/ActionButton';
import { actionKeys, useVisibleActions } from './actions/useVisibleActions';
import { Details } from './Details';
import { opens as isOpener, rowOpen } from './rowOpen';
import { Window } from './Window';

// inner says a click landed on a control of the card, or came through a portal from outside it.
const inner = (e: { target: EventTarget; currentTarget: EventTarget }) => {
  const c = (e.target as HTMLElement).closest('button, a, input, textarea, [role="button"], [role="menu"]');
  return !(e.currentTarget as Node).contains(e.target as Node) || (!!c && c !== e.currentTarget);
};

// EntityCard is the card of an entity the owner keeps: its head, its main button on the right, greyed with why if it
// cannot, a "…" of the rest, rename, off and remove first; a press opens its opener or details. spec: SCR-045, DSCR-040
export function EntityCard({ it, head, quiet }: { it: Item; head: ReactNode; quiet?: boolean }) {
  const ctx = useBlockContext();
  const [open, setOpen] = useState(false);
  const own = isOpener(it.actions);
  const shown = useVisibleActions((it.actions ?? []).filter((a) => !own(a)));
  const main = shown.find((a) => a.primary);
  const rest = shown.filter((a) => a !== main);
  // Only a plain opener, such as a module's Open, takes the press from the details.
  const press = (it.actions ?? []).some(own) ? rowOpen(it.actions, ctx) : {
    'data-opens': true, tabIndex: 0, role: 'button', style: { cursor: 'pointer' },
    onClick: (e: MouseEvent) => { if (!inner(e) && !window.getSelection()?.toString()) setOpen(true); },
    onKeyDown: (e: KeyboardEvent) => { if (e.key === 'Enter' && e.target === e.currentTarget) setOpen(true); },
  };
  return (
    <>
      <div className={s.item} data-item data-entity={show(it.id)} data-tone={it.tone} {...press}>
        <Group gap="xs" wrap="nowrap" align="flex-start" className={s.entity}>
          <div className={`deck-grow ${s.body}`}>{head}</div>
          <Group gap="2xs" wrap="nowrap" data-entity-buttons>
            {main && (main.greyed ? <Greyed act={main} main />
              : <ActionButton act={main} quiet={quiet} marks={{ 'data-main': true }} what={it.title} />)}
            {rest.length > 0 && <More actions={rest} what={it.title} />}
          </Group>
        </Group>
      </div>
      <Window opened={open} onClose={() => setOpen(false)} title={it.title} data-entity-details={show(it.id)}>
        <Stack gap="sm">
          {head}
          {it.details && <Details text={it.details} />}
          <Group gap="2xs" wrap="wrap" data-actions>{buttons(shown, false, it.title)}</Group>
        </Stack>
      </Window>
    </>
  );
}

// More is the "…" of a card: its buttons in the server's order, one an entity cannot press greyed with its reason.
function More({ actions, what }: { actions: Action[]; what?: string }) {
  const { t } = useTranslation();
  const more = useId();
  return (
    <Menu position="bottom-end" keepMounted closeOnItemClick={false} withinPortal shadow="md">
      <Menu.Target>
        <ActionIcon variant="default" size="sm" aria-label={t('More')} data-more={more}><IconDots {...glyph('sm')} /></ActionIcon>
      </Menu.Target>
      <Menu.Dropdown p="2xs" miw="calc(var(--deck-control-sm) * 6)" data-more-menu={more}>
        <Stack gap="3xs">{buttons(actions, true, what)}</Stack>
      </Menu.Dropdown>
    </Menu>
  );
}

// buttons are an entity's buttons; an ask before one names the entity, what.
function buttons(actions: Action[], inMenu?: boolean, what?: string) {
  const keys = actionKeys(actions);
  return actions.map((a, i) => a.greyed ? <Greyed key={keys[i]} act={a} inMenu={inMenu} /> : <ActionButton key={keys[i]} act={a} inMenu={inMenu} what={what} />);
}

// Greyed is a button the entity cannot press, with why beside it; main marks the card's main button.
function Greyed({ act, inMenu, main }: { act: Action; inMenu?: boolean; main?: boolean }) {
  return (
    <Stack gap="3xs" data-greyed={act.verb} data-main={main || undefined}>
      <Button size="xs" variant={inMenu ? 'subtle' : 'default'} justify={inMenu ? 'flex-start' : undefined} fullWidth={inMenu} disabled
        leftSection={actionIcon(act)} data-verb={act.verb} title={act.greyed}>{act.label}</Button>
      <Text size="xs" c="dimmed" px="xs">{act.greyed}</Text>
    </Stack>
  );
}
