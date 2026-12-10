import { memo, useEffect, useRef, useState, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { liveRead } from '../lib/live';
import { widgetTopics } from '../lib/widget';
import type { Message } from '../lib/protocol.gen';
import { ProtocolView } from '../protocol/ProtocolView';
import { Store } from '../protocol/store';
import type { ScreenHost } from '../screen/port';
import { onDevice } from '../screen/cache';
import { run } from '../screen/press';
import { WidgetSize } from '../widgets/size';
import s from './apps.module.css';

// kept is the last widget of each module read, kept on the device, so a card drawn again stands at once while it reads
// anew, after a load too.
const kept = onDevice<Message>('widgets');

// host presses a widget's buttons; the widget is read again by its topics, so a press reads nothing itself.
const host: ScreenHost = { press: (a, key) => run(a, key), read: () => undefined };

// put gives the store a widget read; one of another version of the protocol is not drawn, the card keeps its head.
function put(store: Store, m: Message | undefined) {
  try {
    if (m) store.apply([m], store.ticket());
  } catch {
    // The card stands without it.
  }
  return store;
}

// Living is a module's widget in its card, read once for all sizes, fresh by its topics, shown unread until read; the
// card's height picks its blocks. It draws again only for another module or size.
export const Living = memo(function Living({ project, size, unread }: { project: string; size?: string; unread?: ReactNode }) {
  const lang = useTranslation().i18n.language;
  const key = lang + ' ' + project;
  const [store] = useState(() => put(new Store(), kept.get(key)));
  const [read, setRead] = useState(() => kept.has(key));
  const made = useRef(key);
  useEffect(() => {
    if (made.current !== key) {
      made.current = key;
      put(store, kept.get(key));
      setRead(kept.has(key));
    }
    return liveRead<Message>('deck.widget_get', { project }, (m) => { kept.set(key, m); put(store, m); setRead(true); }, undefined, widgetTopics, false, true);
  }, [key, project, store]);
  return (
    <div className={s.living} data-widget-of={project}>
      {!read && <div className={s.unread} data-widget-unread>{unread}</div>}
      <WidgetSize.Provider value={size}>
        <ProtocolView store={store} host={host} />
      </WidgetSize.Provider>
    </div>
  );
}, (a, b) => a.project === b.project && a.size === b.size);
