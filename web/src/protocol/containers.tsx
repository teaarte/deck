import { createContext, useContext, useEffect, useRef, useState, type ReactNode } from 'react';
import { ActionIcon, Badge, Button, Group, Stack, Tabs, Text, Tooltip } from '@mantine/core';
import s from '../blocks/blocks.module.css';
import { Around } from '../blocks/around';
import { Side } from '../blocks/side';
import { dropParam, href, setParam, useParam, useRoute } from '../app/router';
import { drawDialog } from '../screen/place';
import type { Pulse } from '../hooks/useMenu';
import { useMenuOf } from '../screen/menu';
import { tally } from '../lib/tally';
import type { ScreenProps } from '../lib/catalog.gen';
import { DialogClose } from '../screen/dialogContext';
import { DraftAt } from '../screen/draft';
import { ScreenLead, sideSlot } from '../screen/lead';
import { useStore } from '../lib/store';
import { Port, type BlockPort } from '../screen/port';
import { IconTitle } from '../ui/IconTitle';
import { NamedIcon } from '../ui/NamedIcon';
import { Window } from '../ui/Window';
import { Drawn, useNodes, type NodeProps } from './ProtocolView';
import { FilterPlace, MoreFilters } from '../blocks/Filters';

const ids = (v: unknown): string[] => (Array.isArray(v) ? v.map(String) : []);

// InTab is set inside a tab: a tab there is read by the key of the tab inside one, kept in a parameter of its own.
const InTab = createContext(false);

// Inside is set inside columns: columns there are one column of blocks.
const Inside = createContext(false);

// ScreenBody is the root of a screen or a tab: its title with its dialogs' buttons, the frame's lead under it, and a
// grid of its blocks; a tab asks for its blocks once it is shown.
export function ScreenBody({ p, port }: { p: NodeProps & ScreenProps; port?: BlockPort }) {
  const dialogs = ids(p.dialogs);
  const nodes = useNodes();
  // A dialog without a button stands outside the head, its window alone.
  const buttons = dialogs.filter((id) => (nodes[id]?.props as { button?: boolean } | undefined)?.button !== false);
  const root = !p.name && !!p.title;
  const lead = useContext(ScreenLead);
  const slot = useStore(sideSlot);
  const inTab = useContext(InTab);
  // A title the tab of the frame already says is not said again; the lead takes its place. In a dialog, its tab says it.
  const inDialog = !!useContext(DialogClose);
  const titled = !!p.title && !(inDialog && p.key) && !(root && (lead.place === p.title || (lead.untitled && !inTab)));
  // The frame's lead stands once, under the screen's head, not again under each tab's.
  const under = root && !inTab && lead.under;
  useEffect(() => {
    if (p.key) port?.read('tab', { param: inTab ? 'sub' : 'tab', key: p.key, children: p.children });
  }, [p.key, port]);
  const side = ids(p.side);
  // The filters first among the blocks stand in one row above them.
  const rest = p.children.findIndex((id) => nodes[id]?.kind !== 'filter');
  const top = p.children.slice(0, rest < 0 ? p.children.length : rest);
  // Those marked more wait under More, each set one standing in the row as a chip.
  const folded = top.filter((id) => (nodes[id]?.props as { more?: boolean } | undefined)?.more);
  const inRow = top.filter((id) => !folded.includes(id));
  const body = (
    <Stack gap="lg" data-screen data-span="full">
      {(titled || buttons.length > 0 || under) && (
        <Group justify="space-between" align="center" gap="sm" data-screen-head>
          {titled ? <IconTitle order={2} className={s.screenTitle} title={String(p.title)} icon={p.icon} size="lg" /> : under || <span />}
          {buttons.length > 0 && <Group gap="sm">{buttons.map((id) => <span key={id}><Drawn id={id} /></span>)}</Group>}
        </Group>
      )}
      {dialogs.filter((id) => !buttons.includes(id)).map((id) => <Drawn key={id} id={id} />)}
      {titled && under}
      {top.length > 0 && (
        <Group gap="md" wrap="wrap" data-filters>
          {inRow.map((id) => <Drawn key={id} id={id} />)}
          {folded.length > 0 && <FilterPlace.Provider value="chip">{folded.map((id) => <Drawn key={id} id={id} />)}</FilterPlace.Provider>}
          {folded.length > 0 && <MoreFilters count={folded.length}>{folded.map((id) => <Drawn key={id} id={id} />)}</MoreFilters>}
        </Group>
      )}
      <div className={s.grid} data-grid>
        {p.children.slice(top.length).map((id) => <div key={id} className={s.cell} data-span={p.spans?.[id]}><Drawn id={id} /></div>)}
      </div>
    </Stack>
  );
  return (
    <InTab.Provider value={inTab || !!p.key}>
      <Port.Provider value={port}>
        {side.length > 0 ? <Side slot={slot} blocks={side.map((id) => <div key={id}><Drawn id={id} /></div>)}>{body}</Side> : body}
      </Port.Provider>
    </InTab.Provider>
  );
}

// Columns puts blocks side by side, a child with a weight as wide as that many cells; inside columns, one under another.
export function Columns({ p }: { p: NodeProps }) {
  const inside = useContext(Inside);
  const nodes = useNodes();
  const cells = p.children.map((id) => {
    const weight = (nodes[id]?.props as { weight?: number } | undefined)?.weight;
    return <div key={id} className={s.cell}>{weight ? <div data-span={String(weight)}><Drawn id={id} /></div> : <Drawn id={id} />}</div>;
  });
  return (
    <div data-span="full" data-node="columns">
      {p.title && <Text fw="var(--mantine-font-weight-bold)" mb="xs">{p.title}</Text>}
      {p.description && <Text size="sm" c="dimmed" mb="xs">{p.description}</Text>}
      <Inside.Provider value>
        {inside ? <div className={s.stack} data-column>{cells}</div> : <div className={s.cols} data-columns>{cells}</div>}
      </Inside.Provider>
    </div>
  );
}

// COUNTS are the counts of deck a tab may show beside its title, from the pulse of the menu, kept fresh.
const COUNTS: Record<string, (p: Pulse) => number> = { failures: (p) => (p.failed ?? 0) + (p.errors ?? 0) };

// TabsBody shows one of its tabs at a time; the tab picked is in the address by its key.
export function TabsBody({ p }: { p: NodeProps }) {
  const param = useContext(InTab) ? 'sub' : 'tab';
  const nodes = useNodes();
  const tabs = p.children.map((id) => ({ id, title: nodes[id]?.title ?? '', ...(nodes[id]?.props as { key?: string; icon?: string; count?: string } | undefined) }));
  // Only the counts its tabs show draw it again, not a change of the rest of the menu.
  const counts = useMenuOf((m) => tabs.map((t) => (t.count && COUNTS[t.count] ? COUNTS[t.count](m.pulse) : 0)).join(' ')).split(' ').map(Number);
  tally('tabs');
  const keys = tabs.map((t) => t.key ?? t.title);
  const route = useRoute();
  const at = Math.max(0, keys.indexOf(route.params?.[param] ?? ''));
  return (
    <div data-span="full" data-node="tabs">
      {p.title && <Text fw="var(--mantine-font-weight-bold)" mb="xs">{p.title}</Text>}
      {p.description && <Text size="sm" c="dimmed" mb="xs">{p.description}</Text>}
      <Tabs value={String(at)} onChange={(v) => setParam(param, v === '0' ? null : keys[Number(v)])} keepMounted={false}>
        <Tabs.List>{tabs.map((t, i) => {
          const n = counts[i];
          return (
            <Tabs.Tab key={t.id} value={String(i)} data-tab={keys[i]} leftSection={t.icon ? <NamedIcon name={t.icon} fallback={t.title} size="sm" /> : undefined}
              rightSection={n > 0 ? <Badge size="sm" circle color="red" data-tab-count={t.count}>{n}</Badge> : undefined}>{t.title}</Tabs.Tab>
          );
        })}</Tabs.List>
        <InTab.Provider value>
          {tabs.map((t, i) => <Tabs.Panel key={t.id} value={String(i)} pt="sm"><Around.Provider value={t.title}><Drawn id={t.id} /></Around.Provider></Tabs.Panel>)}
        </InTab.Provider>
      </Tabs>
    </div>
  );
}

// Drafted gives the forms of an open dialog its address, the same before a press reaches the address and after.
function Drafted({ name, children }: { name: string; children: ReactNode }) {
  const route = useRoute();
  return <DraftAt.Provider value={href({ ...route, params: { ...route.params, dialog: name } })}>{children}</DraftAt.Provider>;
}

// Dialog is a button that opens its blocks in a window, or none with button false; the open one is in the address by
// its name. A press opens the window at once and reads its blocks beside it. A compact one is its icon alone.
export function Dialog({ p, port }: { p: NodeProps & { name?: string; primary?: boolean; icon?: string; compact?: boolean; button?: boolean }; port?: BlockPort }) {
  const title = p.title ?? '';
  const name = String(p.name ?? '');
  const nodes = useNodes();
  const there = useParam('dialog') === name;
  // want is the owner's open or close before the address says it; asked, that the press began the read.
  const [want, setWant] = useState<boolean>();
  const asked = useRef(false);
  const open = want ?? there;
  useEffect(() => { if (want === there) setWant(undefined); }, [want, there]);
  const close = () => {
    setWant(false);
    dropParam('dialog');
  };
  const press = () => {
    asked.current = true;
    port?.read('dialog', { dialog: name });
    setWant(true);
    setParam('dialog', name);
  };
  useEffect(() => drawDialog(name), [name]);
  useEffect(() => {
    if (open && !asked.current) port?.read('dialog', { dialog: name });
    if (!open) asked.current = false;
  }, [open, name, port]);
  const holds = (ids: string[]): boolean => ids.some((id) => nodes[id]?.kind === 'table' || holds(nodes[id]?.children ?? []));
  return (
    <>
      {p.button === false ? null : p.compact && p.icon ? (
        <Tooltip label={title}>
          <ActionIcon variant={p.primary ? 'filled' : 'default'} size="lg" aria-label={title} data-dialog-open={name} onClick={press}>
            <NamedIcon name={p.icon} fallback={title} size="md" />
          </ActionIcon>
        </Tooltip>
      ) : (
        <Button variant={p.primary ? 'filled' : 'default'} data-dialog-open={name} onClick={press}
          leftSection={p.icon ? <NamedIcon name={p.icon} fallback={title} size="sm" /> : undefined}>{title}</Button>
      )}
      <Window opened={open} onClose={close} width={holds(p.children) ? 'full' : 'wide'} data-dialog={name}
        title={<Group gap="xs">{p.icon && <NamedIcon name={p.icon} fallback={title} size="md" />}<Text fw="var(--mantine-font-weight-bold)" size="lg">{title}</Text></Group>}>
        <DialogClose.Provider value={close}>
          <Port.Provider value={port}>
            {open && (
              <Drafted name={name}>
                <Around.Provider value={title}>
                  <Stack gap="md">
                    {p.description && <Text size="sm" c="dimmed">{p.description}</Text>}
                    {p.children.map((id) => <Drawn key={id} id={id} />)}
                  </Stack>
                </Around.Provider>
              </Drafted>
            )}
          </Port.Provider>
        </DialogClose.Provider>
      </Window>
    </>
  );
}
