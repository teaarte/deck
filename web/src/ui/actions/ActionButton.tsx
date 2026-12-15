import { useState } from 'react';
import { Button, Text } from '@mantine/core';
import type { Action } from '../../lib/catalog.gen';
import type { Reply } from '../../screen/press';
import { ActionInput } from './ActionInput';
import { ConfirmModal } from './ConfirmModal';
import { Failed } from './Failed';
import { usePress } from './usePress';
import { NamedIcon } from '../NamedIcon';
import { site } from '../rowOpen';

// host is the site an outside button leads to, said beside its label in a menu and on a phone too.
const host = (act: Action) => site(act.url) ? <Text span fz="xs" opacity={0.75} data-site>{site(act.url)}</Text> : undefined;

// actionIcon is the icon a button of the server names, none without one.
export const actionIcon = (act: Action) => act.icon ? <NamedIcon name={act.icon} fallback={act.label ?? ''} size="sm" /> : undefined;

// Marks are the data- attributes a part of the client puts on a button for its own CSS and tests.
export type Marks = Record<`data-${string}`, string | boolean | undefined>;

// ActionButton is one button of a screen: it asks for its input or a confirmation (naming what) first, shows why a
// press failed beside it; a primary is filled unless quiet; went hears the call's answer, as usePress says.
export function ActionButton({ act, params, inMenu, quiet, marks, went, what }: {
  act: Action; params?: Record<string, unknown>; inMenu?: boolean; quiet?: boolean; marks?: Marks; went?: (r: Reply) => void; what?: string;
}) {
  const { busy, label, send, error, said, clear } = usePress(act, went);
  const [typing, setTyping] = useState(false);
  const [asking, setAsking] = useState(false);
  // typed is what the owner typed for a button that also asks first, kept until the yes.
  const [typed, setTyped] = useState<Record<string, unknown>>();
  const variant = inMenu ? 'subtle' : act.primary ? (quiet ? 'light' : 'filled') : 'default';
  if (act.input && !params) {
    const confirm = act.confirm && typed && (
      <ConfirmModal opened={asking} label={label} command={act.command} params={{ ...act.params, ...typed }} what={what} onCancel={() => setAsking(false)}
        onConfirm={() => { setAsking(false); void send(typed).then((r) => { if (r && !r.error) setTyping(false); }); }} />
    );
    if (typing) {
      return (
        <Failed error={error} onClose={clear}>
          <div><ActionInput act={act} busy={busy} label={label} onCancel={() => setTyping(false)} onSend={(text) => {
            if (act.confirm) { setTyped({ [act.input!]: text }); setAsking(true); return; }
            void send({ [act.input!]: text }).then((r) => { if (r && !r.error) setTyping(false); });
          }} />{confirm}</div>
        </Failed>
      );
    }
    return <Button size="xs" variant={variant} justify={inMenu ? 'flex-start' : undefined} fullWidth={inMenu} leftSection={actionIcon(act)} data-verb={act.verb} title={inMenu ? undefined : label} {...marks} onClick={() => setTyping(true)}>{label}</Button>;
  }
  const button = (
    <Failed error={error} said={said} onClose={clear}>
      <Button size="xs" variant={variant} justify={inMenu ? 'flex-start' : undefined} fullWidth={inMenu}
        color={inMenu && act.tone === 'danger' ? 'red' : undefined} loading={busy} data-verb={act.verb} leftSection={actionIcon(act)}
        rightSection={host(act)} title={inMenu ? undefined : label} {...marks} onClick={() => (act.confirm ? setAsking(true) : void send(params))}>{label}</Button>
    </Failed>
  );
  if (!act.confirm) return button;
  return (
    <>
      {button}
      <ConfirmModal opened={asking} label={label} command={act.command} parts={act.parts} params={act.params} what={what} onCancel={() => setAsking(false)} onConfirm={() => { setAsking(false); void send(params); }} />
    </>
  );
}
