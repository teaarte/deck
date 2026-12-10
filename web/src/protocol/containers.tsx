import { createContext, useContext, useEffect } from 'react';
import { ActionIcon, Badge, Button, Group, Stack, Tabs, Text, Tooltip } from '@mantine/core';
import s from '../blocks/blocks.module.css';
import { Around } from '../blocks/around';
import { Side } from '../blocks/side';
import { dropParam, setParam, useRoute } from '../app/router';
import { drawDialog } from '../screen/place';
import { useMenuData, type Pulse } from '../hooks/useMenu';
import type { ScreenProps } from '../lib/catalog.gen';
import { DialogClose } from '../screen/dialogContext';
import { ScreenLead, sideSlot } from '../screen/lead';
import { useStore } from '../lib/store';
import { Port, type BlockPort } from '../screen/port';
import { IconTitle } from '../ui/IconTitle';
import { NamedIcon } from '../ui/NamedIcon';
import { Window } from '../ui/Window';
import { Drawn, useNodes, type NodeProps } from './ProtocolView';

const ids = (v: unknown): string[] => (Array.isArray(v) ? v.map(String) : []);

// InTab is set inside a tab: a tab there is read by the key of the tab inside one, kept in a parameter of its own.
const InTab = createContext(false);

// Inside is set inside columns: columns there are one column of blocks.
const Inside = createContext(false);

// ScreenBody is the root of a screen or a tab: its title with its dialogs' buttons, the frame's lead under it, and a
// grid of its blocks; a tab asks for its blocks once it is shown.
export function ScreenBody({ p, port }: { p: NodeProps & ScreenProps; port?: BlockPort }) {
  const dialogs = ids(p.dialogs);
  const root = !p.name && !!p.title;
  const lead = useContext(ScreenLead);
  const slot = useStore(sideSlot);
  const inTab = useContext(InTab);
  // A title the tab of the frame already says is not said again; the lead takes its place.
  const titled = !!p.title && !(root && (lead.place === p.title || (lead.untitled && !inTab)));
  // The frame's lead stands once, under the screen's head, not again under each tab's.
  const under = root && !inTab && lead.under;
  useEffect(() => {
    if (p.key) port?.read('tab', { param: inTab ? 'sub' : 'tab', key: p.key, children: p.children });
  }, [p.key, port]);
  const side = ids(p.side);
  const body = (
    <Stack gap="lg" data-screen data-span="full">
      {(titled || dialogs.length > 0 || under) && (
        <Group justify="space-between" align="center" gap="sm" data-screen-head>
          {titled ? <IconTitle order={2} className={s.screenTitle} title={String(p.title)} icon={p.icon} size={24} /> : under || <span />}
          {dialogs.length > 0 && <Group gap="sm">{dialogs.map((id) => <span key={id}><Drawn id={id} /></span>)}</Group>}
        </Group>
      )}
      {titled && under}
      <div className={s.grid} data-grid>
        {p.children.map((id) => <div key={id} className={s.cell} data-span={p.spans?.[id]}><Drawn id={id} /></div>)}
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
      {p.title && <Text fw={700} mb="xs">{p.title}</Text>}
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
  const { pulse } = useMenuData();
  const keys = tabs.map((t) => t.key ?? t.title);
  const route = useRoute();
  const at = Math.max(0, keys.indexOf(route.params?.[param] ?? ''));
  return (
    <div data-span="full" data-node="tabs">
      {p.title && <Text fw={700} mb="xs">{p.title}</Text>}
      {p.description && <Text size="sm" c="dimmed" mb="xs">{p.description}</Text>}
      <Tabs value={String(at)} onChange={(v) => setParam(param, v === '0' ? null : keys[Number(v)])} keepMounted={false}>
        <Tabs.List>{tabs.map((t, i) => {
          const n = t.count && COUNTS[t.count] ? COUNTS[t.count](pulse) : 0;
          return (
            <Tabs.Tab key={t.id} value={String(i)} data-tab={keys[i]} leftSection={t.icon ? <NamedIcon name={t.icon} fallback={t.title} size={16} /> : undefined}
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

// Dialog is a button that opens its blocks in a window, which asks for them once it is open; the open one is in the
// address by its name. A compact one is its icon alone; a window that holds a table is full width.
export function Dialog({ p, port }: { p: NodeProps & { name?: string; primary?: boolean; icon?: string; compact?: boolean }; port?: BlockPort }) {
  const title = p.title ?? '';
  const name = String(p.name ?? '');
  const route = useRoute();
  const nodes = useNodes();
  const open = route.params?.dialog === name;
  const close = () => dropParam('dialog');
  useEffect(() => drawDialog(name), [name]);
  useEffect(() => {
    if (open) port?.read('dialog', { dialog: name });
  }, [open, name, port]);
  const holds = (ids: string[]): boolean => ids.some((id) => nodes[id]?.kind === 'table' || holds(nodes[id]?.children ?? []));
  return (
    <>
      {p.compact && p.icon ? (
        <Tooltip label={title}>
          <ActionIcon variant={p.primary ? 'filled' : 'default'} size="lg" aria-label={title} data-dialog-open={name} onClick={() => setParam('dialog', name)}>
            <NamedIcon name={p.icon} fallback={title} size={18} />
          </ActionIcon>
        </Tooltip>
      ) : (
        <Button variant={p.primary ? 'filled' : 'default'} data-dialog-open={name} onClick={() => setParam('dialog', name)}
          leftSection={p.icon ? <NamedIcon name={p.icon} fallback={title} size={16} /> : undefined}>{title}</Button>
      )}
      <Window opened={open} onClose={close} width={holds(p.children) ? 'full' : 'wide'} data-dialog={name}
        title={<Group gap={8}>{p.icon && <NamedIcon name={p.icon} fallback={title} size={20} />}<Text fw={700} size="lg">{title}</Text></Group>}>
        <DialogClose.Provider value={close}>
          <Port.Provider value={port}>
            {open && (
              <Around.Provider value={title}>
                <Stack gap="md">
                  {p.description && <Text size="sm" c="dimmed">{p.description}</Text>}
                  {p.children.map((id) => <Drawn key={id} id={id} />)}
                </Stack>
              </Around.Provider>
            )}
          </Port.Provider>
        </DialogClose.Provider>
      </Window>
    </>
  );
}
