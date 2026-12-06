import { Pending } from '../../ui/Pending';
import { lazy, Suspense } from 'react';
import type { CustomValue } from '../../lib/catalog.gen';
import { blockImpl } from '../blockImpl';
import { plain } from '../../protocol/plain';

const Custom = lazy(() => import('./Custom').then((m) => ({ default: m.Custom })));

export const customPlain = plain('custom', (_, d) => <Suspense fallback={<Pending />}><Custom value={d.value as CustomValue} /></Suspense>);
export const custom = blockImpl(customPlain);
