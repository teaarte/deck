import { useContext, useRef, useState, type ReactNode } from 'react';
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

export type Span = 1 | 2 | 'full';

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
      <Stack gap={6} align="flex-start" data-broken>
        <Group gap={8} wrap="nowrap" align="flex-start">
          <IconAlertTriangle size={18} stroke={1.5} color="var(--mantine-color-red-filled)" />
          <Text size="sm" lh={1.5} data-broken-hint>{data.hint || t('This block is broken')}</Text>
        </Group>
        {data.error && <Details text={data.error} />}
      </Stack>
    );
  }
  else if (own) body = own;
  else if (data.state === 'empty') {
    body = data.empty && (
      <Group gap={8} c="dimmed" wrap="nowrap">
        <IconInbox size={18} stroke={1.5} />
        <Text size="sm" c="dimmed" data-empty>{data.empty}</Text>
      </Group>
    );
  }
  else body = children(data);
  if (small) {
    return (
      <section className={s.small} aria-label={title} data-block data-small data-span={String(span ?? 1)}>
        {named && <Text size="xs" fw={700} c="dimmed" className={s.bareTitle}>{named}</Text>}
        {body}
      </section>
    );
  }
  if (bare === 'plain') return <section className={s.bare} aria-label={title} data-block data-bare="plain" data-span={String(span ?? 1)}>{body}</section>;
  if (bare === 'row') {
    return (
      <section className={s.bareRow} aria-label={title} data-block data-bare="row" data-span={String(span ?? 1)}>
        {named && <Text size="sm" fw={700} c="dimmed" className={s.bareTitle}>{named}</Text>}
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
        <IconChevronRight size={18} className={s.foldChevron} />
        <IconTitle order={3} className={s.blockTitle} title={named ?? title} icon={icon} size={18} block />
        {count !== undefined && data?.state !== 'error' && <Badge variant="light" color="gray" data-fold-count>{count}{data?.more ? '+' : ''}</Badge>}
      </UnstyledButton>
    );
    if (!open) return <Card padding="lg" className={s.block} data-block data-surface="block" data-collapsed data-span={String(span ?? 1)}>{head}</Card>;
    return (
      <Card padding="lg" className={s.block} data-block data-surface="block" data-collapsed="open" data-span={String(span ?? 1)}>
        <Stack gap="sm">
          {head}
          {description && <Text size="sm" c="dimmed" lh={1.5} data-description>{description}</Text>}
          <Filters filters={data?.filters} port={port} />
          {body}
        </Stack>
      </Card>
    );
  }
  return (
    <Card padding="lg" className={s.block} data-block data-surface="block" data-span={String(span ?? 1)}>
      <Stack gap="sm">
        {named || !!data?.head?.length ? (
          <Group justify="space-between">
            {named ? (
              <IconTitle order={3} className={s.blockTitle} title={named} icon={icon} size={18} block />
            ) : <span />}
            <Group gap="xs">
              {!!data?.head?.length && <Actions actions={data.head} quiet={quiet} />}
              {stale}
            </Group>
          </Group>
        ) : stale}
        {description && <Text size="sm" c="dimmed" mt={title ? -6 : 0} lh={1.5} data-description>{description}</Text>}
        <Filters filters={data?.filters} port={port} />
        {body}
        {!!data?.more && data.state === 'ready' && (port
          ? <Anchor component="button" size="xs" onClick={() => port.read('more')} data-more={data.more}>{t('Show more · {{count}} left', { count: data.more })}</Anchor>
          : <Text size="xs" c="dimmed" data-more={data.more}>{t('{{count}} more not shown', { count: data.more })}</Text>)}
      </Stack>
    </Card>
  );
}
