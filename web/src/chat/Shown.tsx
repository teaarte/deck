import { useContext, useState } from 'react';
import { Button, Group, Stack, Text, UnstyledButton } from '@mantine/core';
import { IconCheck, IconChevronDown, IconChevronRight } from '@tabler/icons-react';
import { useTranslation } from 'react-i18next';
import type { Action, Data } from '../lib/catalog.gen';
import { sentAt } from '../lib/format';
import type { ChatData } from './chatData';
import { Around, Small } from '../blocks/around';
import { Still } from '../blocks/form/Form';
import { renderers, Unknown } from '../protocol/registry';
import { Port } from '../screen/port';
import { ActionButton } from '../ui/actions/ActionButton';
import s from './chat.module.css';
import { glyph } from '../theme/scales';

type Block = NonNullable<ChatData['messages'][number]['block']>;
type Option = { label: string; description?: string; action?: Action };

// Choice is options as buttons that answer the block; once answered, the one picked stands out and none presses.
function Choice({ data, picked }: { data: Data; picked?: string }) {
  const options = ((data.value as { options?: Option[] } | undefined)?.options ?? []);
  return (
    <Group gap="xs" data-shown-options>
      {options.map((o) => o.action
        ? <span key={o.label} title={o.description}><ActionButton act={o.action} /></span>
        : <Button key={o.label} size="xs" variant={o.label === picked ? 'filled' : 'default'} disabled={o.label !== picked} title={o.description}
          leftSection={o.label === picked ? <IconCheck {...glyph('sm')} /> : undefined} data-picked={o.label === picked || undefined}>{o.label}</Button>)}
    </Group>
  );
}

// Body is the block a message shows, drawn without its frame by the registry that draws a screen's blocks; a choice is
// the chat's own, the buttons that answer it.
function Body({ b }: { b: Block }) {
  const port = useContext(Port);
  if (b.type === 'choice') return <Choice data={b.data} picked={b.answered?.choice} />;
  const draw = renderers[b.type];
  if (!draw) return <Unknown kind={b.type} />;
  const p = { ...b.props, id: b.type, kind: b.type, title: b.title || undefined, children: [] };
  return (
    <Small.Provider value>
      <Still.Provider value={!!b.answered}>{draw(p, b.data, port)}</Still.Provider>
    </Small.Provider>
  );
}

// Shown is the one block a message of the master shows under its text; a form answered folds into a line that opens
// it as it was sent, the answer itself being the owner's next message.
export function Shown({ b }: { b: Block }) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);
  const folded = b.type === 'form' && !!b.answered;
  if (folded) {
    return (
      <div className={s.shown} data-shown={b.type} data-answered>
        <UnstyledButton className={s.shownFold} onClick={() => setOpen(!open)} aria-expanded={open} data-shown-fold>
          <IconCheck {...glyph('sm')} className={s.shownDone} />
          <Text size="sm" fw="var(--mantine-font-weight-medium)" truncate className="deck-grow">{[b.title || t('Answered'), sentAt(b.answered!.at)].filter(Boolean).join(' · ')}</Text>
          {open ? <IconChevronDown {...glyph('sm')} /> : <IconChevronRight {...glyph('sm')} />}
        </UnstyledButton>
        {open && <div className={s.shownBody}><Around.Provider value={b.title}><Body b={b} /></Around.Provider></div>}
      </div>
    );
  }
  return (
    <Stack gap="xs" className={s.shown} data-shown={b.type} data-answered={b.answered ? true : undefined}>
      {b.type === 'choice' && b.title && <Text size="sm" fw="var(--mantine-font-weight-medium)">{b.title}</Text>}
      <Body b={b} />
    </Stack>
  );
}
