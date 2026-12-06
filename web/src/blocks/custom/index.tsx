import { Pending } from '../../ui/Pending';
import { lazy, Suspense } from 'react';
import type { CustomValue } from '../../lib/catalog.gen';
import { plain } from '../../protocol/plain';

const Custom = lazy(() => import('./Custom').then((m) => ({ default: m.Custom })));

export const customPlain = plain<{ id: string }>('custom', (p, d) => <Suspense fallback={<Pending />}><Custom value={d.value as CustomValue} id={p.id} /></Suspense>);
