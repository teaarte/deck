import type { Shown } from '../../lib/format';
import { DataTable } from './DataTable';
import { plain } from '../../protocol/plain';

export const tablePlain = plain<{ columns: (Shown & { label: string })[] }>('table', (p, d) => <DataTable columns={p.columns} rows={d.rows ?? []} searched={d.filters?.some((f) => f.search)} />);
