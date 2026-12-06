import { Catalog, type ComponentApi } from '@a2ui/web_core/v0_9';
import { createComponentImplementation } from '@a2ui/react/v0_9';
import catalogSchema from '../lib/catalogSchema';
import { usePort } from '../screen/port';
import { Framed, type BlockProps, type Plain } from '../protocol/plain';

const loaded = Catalog.fromSchema(catalogSchema);

// api is the component of the catalog by its name.
export const api = (name: string): ComponentApi => {
  const c = loaded.components.get(name);
  if (!c) throw new Error('catalog has no ' + name);
  return c;
};

export type { BlockProps } from '../protocol/plain';

// blockImpl is the A2UI component of a plain block of the catalog, drawn in its frame with the port of its id.
export function blockImpl<P = object>(of: Plain<P>) {
  return createComponentImplementation(api(of.kind), ({ props, context }) => {
    const p = props as BlockProps & P;
    const port = usePort(context.componentModel.id);
    return <Framed of={of} p={p} d={p.data} port={port} />;
  });
}

type Children = (string | { id: string; basePath?: string })[];

// children are the ids of a container's components, plain or with the path of their data.
export const children = (v: unknown): Children => (Array.isArray(v) ? v : []) as Children;
