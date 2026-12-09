import { Pending } from '../../ui/Pending';
import { lazy, Suspense, useContext } from 'react';
import type { ChartValue } from '../../lib/catalog.gen';
import type { Shown } from '../../lib/format';
import { plain } from '../../protocol/plain';
import { WidgetSize } from '../../widgets/size';

const Chart = lazy(() => import('./Chart').then((m) => ({ default: m.Chart })));

export const chartPlain = plain<Shown & { kind?: string }>('chart', (p, d) => <Charted p={p} value={d.value as ChartValue} />);

// Charted is the chart of a block; in a widget's card it takes the room the card leaves it.
function Charted({ p, value }: { p: Shown & { kind?: string }; value: ChartValue }) {
  const card = useContext(WidgetSize) !== undefined;
  return (
    <Suspense fallback={<Pending />}>
      <div data-chart-block><Chart value={value} kind={p.kind} s={p} h={card ? '100%' : undefined} /></div>
    </Suspense>
  );
}
