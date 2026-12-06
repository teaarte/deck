import type { ActionsValue } from '../lib/catalog.gen';
import { Actions } from '../ui/actions/Actions';
import { blockImpl } from './blockImpl';
import { plain } from '../protocol/plain';

// actions is a group of buttons on its own.
export const actionsPlain = plain('actions', (_, d) => <Actions actions={d.value as ActionsValue | undefined} />);
export const actions = blockImpl(actionsPlain);
