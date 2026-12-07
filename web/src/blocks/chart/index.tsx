import { Pending } from '../../ui/Pending';
import { lazy, Suspense } from 'react';
import type { ChartValue } from '../../lib/catalog.gen';
import type { Shown } from '../../lib/format';
import { plain } from '../../protocol/plain';

const Chart = lazy(() => import('./Chart').then((m) => ({ default: m.Chart })));

export const chartPlain = plain<Shown & { kind?: string }>('chart', (p, d) => <Charted p={p} value={d.value as ChartValue} />);

// Charted is the chart of a block.
function Charted({ p, value }: { p: Shown & { kind?: string }; value: ChartValue }) {
  return (
    <Suspense fallback={<Pending />}>
      <div data-chart-block><Chart value={value} kind={p.kind} s={p} /></div>
    </Suspense>
  );
}
