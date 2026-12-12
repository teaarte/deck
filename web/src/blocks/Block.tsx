import { createContext, useContext, useRef, useState, type ReactNode } from 'react';
import { Anchor, Badge, Card, Group, Stack, Text, UnstyledButton } from '@mantine/core';
import { useTranslation } from 'react-i18next';
import { IconAlertTriangle, IconChevronRight, IconInbox } from '@tabler/icons-react';
import type { Data } from '../lib/catalog.gen';
import s from './blocks.module.css';
import { IconTitle } from '../ui/IconTitle';
import { Pending } from '../ui/Pending';
import { Details } from '../ui/Details';
import { tally } from '../lib/tally';
import type { BlockPort } from '../screen/port';
import { Actions } from '../ui/actions/Actions';
import { Around, Small } from './around';
import { Filters } from './Filters';
import { ScreenLead } from '../screen/lead';
import { glyph } from '../theme/scales';

export type Span = 1 | 2 | 'full';

// Compact is set where blocks stand close, as in Today: a block's padding and gaps a step smaller. spec: SCR-023
export const Compact = createContext(false);


// Bare is a block without its frame: in a row after its title, or plain with its title for screen readers alone.
export type Bare = 'row' | 'plain' | undefined;

// Block is the frame of a block: title, head buttons, icon, description, filters, state, own look of nothing, how many
// items its limit left out; a collapsed one is its title until a press opens it, then with how many it holds.
export function Block({ title, icon, span, description, collapsed, data, port, empty, bare, children }: {
  title?: string; icon?: string; span?: Span; description?: string; collapsed?: boolean; data?: Data; port?: BlockPort;
  empty?: (d: Data) => ReactNode; bare?: Bare; children: (d: Data) => ReactNode;
}) {
  const [open, setOpen] = useState(!collapsed);
  // The first open reads the block and keeps it read with the screen from then on, though data cached may show already.
  const asked = useRef(false);
  const { t } = useTranslation();
  // A title the tab or the dialog around says already is not said again.
  const named = title !== useContext(Around) ? title : undefined;
  const small = useContext(Small);
  const { quiet } = useContext(ScreenLead);
  const compact = useContext(Compact);
  const pad = compact ? 'sm' : 'lg';
  const gap = compact ? 'xs' : 'sm';
  tally('block');
  let body: ReactNode;
  // The mark of old data shows while the page's root says the live connection is down, so no block follows it.
  const stale = <span className={s.stale}><Badge color="yellow" variant="light" title={t('The live connection is down; this may be old')}>{t('Out of date')}</Badge></span>;
  const own = data?.state === 'empty' ? empty?.(data) : undefined;
  // An empty block the server says is of no use, or with no word of its own for nothing, stands out of sight; its
  // buttons, filters or fold keep it drawn.
  const kept = collapsed || !!data?.head?.length || !!data?.filters?.length;
  if (data?.state === 'empty' && (data.quiet || (!data.empty && !own && !kept))) return null;
  if (!data) body = <Pending text={t('Loading…')} />;
  else if (data.state === 'error') {
    // A broken block says what broke and what to do in plain words; the error itself stays folded.
    body = (
      <Stack gap="xs" align="flex-start" data-broken>
        <Group gap="xs" wrap="nowrap" align="flex-start">
          <IconAlertTriangle {...glyph('sm')} color="var(--mantine-color-red-filled)" />
          <Text size="sm" data-broken-hint>{data.hint || t('This block is broken')}</Text>
        </Group>
        {data.error && <Details text={data.error} />}
      </Stack>
    );
  }
  else if (own) body = own;
  else if (data.state === 'empty') {
    body = data.empty && (
      <Group gap="xs" c="dimmed" wrap="nowrap">
        <IconInbox {...glyph('sm')} />
        <Text size="sm" c="dimmed" data-empty>{data.empty}</Text>
      </Group>
    );
  }
  else body = children(data);
  if (small) {
    return (
      <section className={s.small} aria-label={title} data-block data-small data-span={String(span ?? 1)}>
        {named && <Text size="xs" fw="var(--mantine-font-weight-bold)" c="dimmed" className={s.bareTitle}>{named}</Text>}
        {body}
      </section>
    );
  }
  if (bare === 'plain') return <section className={s.bare} aria-label={title} data-block data-bare="plain" data-span={String(span ?? 1)}>{body}</section>;
  if (bare === 'row') {
    return (
      <section className={s.bareRow} aria-label={title} data-block data-bare="row" data-span={String(span ?? 1)}>
        {named && <Text size="sm" fw="var(--mantine-font-weight-bold)" c="dimmed" className={s.bareTitle}>{named}</Text>}
        {body}
      </section>
    );
  }
  if (collapsed && title) {
    const count = data?.items?.length ?? data?.rows?.length;
    const head = (
      <UnstyledButton className={s.fold} aria-expanded={open} data-fold={open ? 'open' : 'closed'} onClick={() => {
        if (!open && !asked.current && port) {
          asked.current = true;
          port.read('unfold');
        }
        setOpen(!open);
      }}>
        <IconChevronRight {...glyph('sm')} className={s.foldChevron} />
        <IconTitle order={3} className={s.blockTitle} title={named ?? title} icon={icon} size="md" block />
        {count !== undefined && data?.state !== 'error' && <Badge variant="light" color="gray" data-fold-count>{count}{data?.more ? '+' : ''}</Badge>}
      </UnstyledButton>
    );
    if (!open) return <Card padding={pad} className={s.block} data-block data-surface="block" data-collapsed data-compact={compact || undefined} data-span={String(span ?? 1)}>{head}</Card>;
    return (
      <Card padding={pad} className={s.block} data-block data-surface="block" data-collapsed="open" data-compact={compact || undefined} data-span={String(span ?? 1)}>
        <Stack gap={gap}>
          {head}
          {description && <Text size="sm" c="dimmed" data-description>{description}</Text>}
          <Filters filters={data?.filters} port={port} />
          {body}
        </Stack>
      </Card>
    );
  }
  return (
    <Card padding={pad} className={s.block} data-block data-surface="block" data-compact={compact || undefined} data-span={String(span ?? 1)}>
      <Stack gap={gap}>
        {named || !!data?.head?.length ? (
          <Group justify="space-between" data-block-head>
            {named ? (
              <IconTitle order={3} className={s.blockTitle} title={named} icon={icon} size="md" block />
            ) : <span />}
            <Group gap="xs">
              {!!data?.head?.length && <Actions actions={data.head} quiet={quiet} />}
              {stale}
            </Group>
          </Group>
        ) : stale}
        {description && <Text size="sm" c="dimmed" className={title ? s.under : undefined} data-description>{description}</Text>}
        <Filters filters={data?.filters} port={port} />
        {body}
        {!!data?.more && data.state === 'ready' && (port
          ? <Anchor component="button" size="xs" onClick={() => port.read('more')} data-more={data.more}>{t('Show more · {{count}} left', { count: data.more })}</Anchor>
          : <Text size="xs" c="dimmed" data-more={data.more}>{t('{{count}} more not shown', { count: data.more })}</Text>)}
      </Stack>
    </Card>
  );
}
