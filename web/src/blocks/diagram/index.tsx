import { plain } from '../../protocol/plain';
import { Diagram } from './Diagram';

// diagram draws nodes and the links between them: what leads to what, left to right, the nodes with no link below.
export const diagramPlain = plain('diagram', (_, d) => <Diagram items={d.items ?? []} />);
