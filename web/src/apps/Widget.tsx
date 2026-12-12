import { memo, type ReactNode } from 'react';
import { useWidget } from '../lib/widget';
import { ProtocolView } from '../protocol/ProtocolView';
import type { ScreenHost } from '../screen/port';
import { run } from '../screen/press';
import { WidgetSize } from '../widgets/size';
import s from './apps.module.css';

// host presses a widget's buttons; the widget is read again by its topics, so a press reads nothing itself.
const host: ScreenHost = { press: (a, key) => run(a, key), read: () => undefined };

// Living is a module's widget in its card, read once for all sizes, fresh by its topics, shown unread until read; the
// card's height picks its blocks. It draws again only for another module or size.
export const Living = memo(function Living({ project, size, unread }: { project: string; size?: string; unread?: ReactNode }) {
  const { store, read } = useWidget({ project }, { late: true, keep: project });
  return (
    <div className={s.living} data-widget-of={project}>
      {!read && <div className={s.unread} data-widget-unread>{unread}</div>}
      <WidgetSize.Provider value={size}>
        <ProtocolView store={store} host={host} />
      </WidgetSize.Provider>
    </div>
  );
}, (a, b) => a.project === b.project && a.size === b.size);
