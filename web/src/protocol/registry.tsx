import { useContext, useEffect, type ReactNode } from 'react';
import { Alert, Select, Stack, Text, UnstyledButton } from '@mantine/core';
import { useTranslation } from 'react-i18next';
import { setParam } from '../app/router';
import type { Data, FilterProps, ScreenProps } from '../lib/catalog.gen';
import type { Widget } from '../lib/protocol.gen';
import type { BlockPort } from '../screen/port';
import { Pending } from '../ui/Pending';
import { Picks } from '../blocks/side';
import { actionsPlain } from '../blocks/actions';
import { appearancePlain } from '../blocks/appearance';
import { cardPlain } from '../blocks/card';
import { chartPlain } from '../blocks/chart';
import { chatPlain } from '../blocks/chat';
import { customPlain } from '../blocks/custom';
import { documentPlain } from '../blocks/document';
import { formPlain } from '../blocks/form';
import { listPlain } from '../blocks/list';
import { logPlain } from '../blocks/log';
import { mediaPlain } from '../blocks/media';
import { statPlain } from '../blocks/stat';
import { tablePlain } from '../blocks/table';
import { WidgetView } from '../widgets/WidgetView';
import { Columns, Dialog, ScreenBody, TabsBody } from './containers';
import { Framed, type Plain } from './plain';
import type { NodeProps } from './ProtocolView';

// Renderer draws a node of its kind with its data and the port of its block.
export type Renderer = (p: NodeProps, d: Data | undefined, port: BlockPort | undefined) => ReactNode;

const ALL = '\u0000all';

// Filter is a pick of the side panel that sets a param of the screen in its address; the screen is read again with it.
function Filter({ p, d }: { p: NodeProps & FilterProps; d?: Data }) {
  const { t } = useTranslation();
  const mark = useContext(Picks);
  const f = d?.filters?.[0];
  const value = f?.value || null;
  useEffect(() => mark(p.param, !!value), [mark, p.param, value]);
  if (!f) return <Pending />;
  // All is a pick of its own: a filter with a default starts on it, and all stays picked in the address.
  return (
    <Select size="sm" label={f.label || p.title} value={value ?? ALL} comboboxProps={{ withinPortal: true }} allowDeselect={false}
      data={[{ value: ALL, label: t('All') }, ...f.options.map((o, i) => ({ value: o, label: f.labels?.[i] ?? o }))]}
      onChange={(v) => setParam(f.field, v === ALL ? '' : v)} data-side-filter={f.field} />
  );
}

// Unknown stands for a node of a kind this client does not know: the web client of a newer deck may.
export function Unknown({ kind }: { kind: string }) {
  const { t } = useTranslation();
  return (
    <Alert color="gray" data-unknown={kind}>
      <Stack gap="xs" align="flex-start">
        <Text size="sm">{t('This client cannot show a {{type}} block.', { type: kind })}</Text>
        <UnstyledButton component="a" href={location.href} onClick={() => location.reload()}>
          <Text c="blue" size="sm">{t('Open in web')}</Text>
        </UnstyledButton>
      </Stack>
    </Alert>
  );
}

// PLAIN are deck's blocks of the catalog, each drawn in its frame.
const PLAIN: Plain<any>[] = [
  tablePlain, listPlain, cardPlain, statPlain, chartPlain, mediaPlain, actionsPlain, logPlain, formPlain, customPlain, documentPlain,
  appearancePlain,
];

// renderers are the one registry of the adapter: each kind of node, a block or a container, by its renderer.
export const renderers: Record<string, Renderer> = {
  ...Object.fromEntries(PLAIN.map((b): [string, Renderer] => [b.kind, (p, d, port) => <Framed of={b} p={p} d={d} port={port} />])),
  // The chat draws its messages' blocks by this registry, so its block is read only when drawn: the imports are a cycle.
  chat: (p, d, port) => <Framed of={chatPlain} p={p} d={d} port={port} />,
  screen: (p, _, port) => <ScreenBody p={p as NodeProps & ScreenProps} port={port} />,
  columns: (p) => <Columns p={p} />,
  tabs: (p) => <TabsBody p={p} />,
  dialog: (p, _, port) => <Dialog p={p} port={port} />,
  filter: (p, d) => <Filter p={p as NodeProps & FilterProps} d={d} />,
  widget: (p, d, port) => <WidgetView id={p.id} title={p.title} widget={p.widget as Widget} d={d} port={port} />,
};
