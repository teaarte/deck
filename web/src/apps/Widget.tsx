import { memo } from 'react';
import type { MenuEntry } from '../hooks/useMenu';
import { useWidget } from '../lib/widget';
import { ProtocolView } from '../protocol/ProtocolView';
import type { ScreenHost } from '../screen/port';
import { run } from '../screen/press';
import { WidgetSize } from '../widgets/size';
import s from './apps.module.css';
import { StateLine } from './Tile';

// host presses a widget's buttons; the widget is read again by its topics, so a press reads nothing itself.
const host: ScreenHost = { press: (a, key) => run(a, key), read: () => undefined };

// Living is a module's widget in its card, read once for all sizes, fresh by its topics; until read, or when none of
// its blocks has data, the card shows the module's state line instead. It draws again for another module, size or entry.
export const Living = memo(function Living({ project, size, entry }: { project: string; size?: string; entry: MenuEntry }) {
  const { store, read } = useWidget({ project }, { late: true, keep: project });
  const empty = read && store.data[store.root ?? '']?.state === 'empty';
  return (
    <div className={s.living} data-widget-of={project} data-widget-empty={empty || undefined}>
      <WidgetSize.Provider value={size}>
        <ProtocolView store={store} host={host} />
      </WidgetSize.Provider>
      {(!read || empty) && <div className={s.unread} data-widget-unread={!read || undefined}><StateLine m={entry} linked /></div>}
    </div>
  );
}, (a, b) => a.project === b.project && a.size === b.size && a.entry === b.entry);
