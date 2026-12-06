import type { ReactNode } from 'react';
import type { Data } from '../lib/catalog.gen';
import { Port, type BlockPort } from '../screen/port';
import { Block, type Bare, type Span } from '../blocks/Block';

export type BlockProps = { title?: string; icon?: string; span?: Span; description?: string; collapsed?: boolean; data?: Data };

// Look is how a block stands apart from the frame: its own look of nothing, no frame at all, or a frame of its own
// that draws the state of its data itself, before it comes too.
export type Look<P> = { empty?: (p: BlockProps & P, d: Data) => ReactNode; bare?: (p: BlockProps & P, d?: Data) => Bare; own?: boolean };

export type Body<P> = (p: BlockProps & P, d: Data, port: BlockPort | undefined) => ReactNode;

// Plain is a block of the catalog as the adapter draws it: its kind, its body and its look, with no renderer around.
export type Plain<P = object> = { kind: string; body: Body<P>; look: Look<P> };

export const plain = <P = object>(kind: string, body: Body<P>, look: Look<P> = {}): Plain<P> => ({ kind, body, look });

// Framed draws a block in its frame: title, icon, span, description, filters and state, in the look it asks for; the
// buttons inside press through its port.
export function Framed<P>({ of, p, d, port }: { of: Plain<P>; p: BlockProps & P; d?: Data; port?: BlockPort }) {
  const { body, look } = of;
  if (look.own) return <Port.Provider value={port}>{body(p, d!, port)}</Port.Provider>;
  return (
    <Port.Provider value={port}>
      <Block title={p.title} icon={p.icon} span={p.span} description={p.description} collapsed={p.collapsed} data={d} port={port}
        empty={look.empty && ((x) => look.empty!(p, x))} bare={look.bare?.(p, d)}>{(x) => body(p, x, port)}</Block>
    </Port.Provider>
  );
}
