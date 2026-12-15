import { createContext, memo, useContext, useRef, useSyncExternalStore, type ReactNode } from 'react';
import catalogSchema from '../lib/catalogSchema';
import type { Data } from '../lib/catalog.gen';
import { Host, usePort, type ScreenHost } from '../screen/port';
import { renderers, Unknown } from './registry';
import type { Store } from './store';

// NodeProps are what a renderer gets of a node: its props with its id, title, description and children; a prop
// named kind stays the block's own (a chart's line or bar), never the node's kind.
export type NodeProps = Record<string, unknown> & { id: string; title?: string; description?: string; children: string[] };

const Kept = createContext<Store | undefined>(undefined);

// PARTS are the props of each kind beside data that are block data too, at the data of `<id>-<prop>`.
const PARTS: Record<string, string[]> = Object.fromEntries(Object.entries(catalogSchema.components as Record<string, { properties: Record<string, { $ref?: string }> }>)
  .map(([kind, c]) => [kind, Object.entries(c.properties).filter(([k, p]) => k !== 'data' && p.$ref === '#/$defs/blockData').map(([k]) => k)]));
const NONE: string[] = [];

// useParts is the data of the parts of a node, the same object while none of them changed.
function useParts(store: Store, id: string, names: string[]) {
  const was = useRef<{ keys: unknown[]; v: Record<string, Data | undefined> }>(undefined);
  return useSyncExternalStore(store.listen, () => {
    const keys = names.map((n) => store.data[`${id}-${n}`]);
    if (was.current && keys.every((k, i) => k === was.current!.keys[i])) return was.current.v;
    was.current = { keys, v: Object.fromEntries(names.map((n, i) => [n, keys[i]])) };
    return was.current.v;
  });
}

// Drawn draws the node of id from the store around by the renderer of its kind, with the port of its id; it draws
// again only when its node, its data or a context it reads changes, not when the node around it draws.
export const Drawn = memo(function Drawn({ id }: { id: string }) {
  const store = useContext(Kept)!;
  const node = useSyncExternalStore(store.listen, () => store.nodes[id]);
  const data = useSyncExternalStore(store.listen, () => store.data[id]);
  const parts = useParts(store, id, (node && PARTS[node.kind]) ?? NONE);
  const port = usePort(id);
  if (!node) return null;
  const props: NodeProps = { ...node.props, ...parts, id, title: node.title, description: node.description, children: node.children ?? [],
    ...(node.widget ? { widget: node.widget } : {}) };
  const draw = renderers[node.kind];
  return <>{draw ? draw(props, data, port) : <Unknown kind={node.kind} />}</>;
});

// ProtocolView draws a screen or a widget of the protocol from its store; its blocks press and read through host.
export function ProtocolView({ store, host }: { store: Store; host?: ScreenHost }): ReactNode {
  const root = useSyncExternalStore(store.listen, () => store.root);
  if (!root) return null;
  return (
    <Kept.Provider value={store}>
      <Host.Provider value={host}><Drawn id={root} /></Host.Provider>
    </Kept.Provider>
  );
}

// useNodes is every node of the store around by its id, for a container that reads its children's props.
export function useNodes() {
  const store = useContext(Kept)!;
  return useSyncExternalStore(store.listen, () => store.nodes);
}
