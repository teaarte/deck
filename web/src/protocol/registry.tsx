import type { ReactNode } from 'react';
import { Alert, Stack, Text, UnstyledButton } from '@mantine/core';
import { useTranslation } from 'react-i18next';
import { setParam, useRoute } from '../app/router';
import type { Data, FilterProps, ScreenProps } from '../lib/catalog.gen';
import type { Widget } from '../lib/protocol.gen';
import type { BlockPort } from '../screen/port';
import { Pending } from '../ui/Pending';
import { Filter } from '../blocks/Filters';
import { actionsPlain } from '../blocks/actions';
import { appearancePlain } from '../blocks/appearance';
import { cardPlain } from '../blocks/card';
import { chartPlain } from '../blocks/chart';
import { customPlain } from '../blocks/custom';
import { diagramPlain } from '../blocks/diagram';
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

// TopFilter is a filter at the top of a screen or a tab: its pick shows at once, goes into the address and reads again
// only the blocks after it.
function TopFilter({ p, d, port }: { p: NodeProps & FilterProps; d?: Data; port?: BlockPort }) {
  const route = useRoute();
  const f = d?.filters?.[0];
  if (!f) return <Pending />;
  const params = route.params ?? {};
  // All is a pick of its own: a filter with a default starts on it, and all stays picked in the address.
  return <Filter f={f} label={f.label || p.title} value={f.field in params ? params[f.field] : undefined} attrs={{ 'data-top-filter': f.field }}
    onPick={(v) => (port ? port.read('pick', { param: f.field, value: v }) : setParam(f.field, v))} />;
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
  appearancePlain, diagramPlain,
];

// renderers are the one registry of the adapter: each kind of node, a block or a container, by its renderer.
export const renderers: Record<string, Renderer> = {
  ...Object.fromEntries(PLAIN.map((b): [string, Renderer] => [b.kind, (p, d, port) => <Framed of={b} p={p} d={d} port={port} />])),
  screen: (p, _, port) => <ScreenBody p={p as NodeProps & ScreenProps} port={port} />,
  columns: (p) => <Columns p={p} />,
  tabs: (p) => <TabsBody p={p} />,
  dialog: (p, _, port) => <Dialog p={p} port={port} />,
  filter: (p, d, port) => <TopFilter p={p as NodeProps & FilterProps} d={d} port={port} />,
  widget: (p, _, port) => <WidgetView id={p.id} title={p.title} widget={p.widget as Widget} blocks={p.children} port={port} />,
};
