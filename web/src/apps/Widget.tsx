import { useEffect, useState, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { liveRead } from '../lib/live';
import { widgetTopics } from '../lib/widget';
import type { Message } from '../lib/protocol.gen';
import { ProtocolView } from '../protocol/ProtocolView';
import { Store } from '../protocol/store';
import type { ScreenHost } from '../screen/port';
import { run } from '../screen/press';
import { WidgetSize } from '../widgets/WidgetView';
import s from './apps.module.css';

// kept is the last widget of each module read in this tab, so a card drawn again stands at once while it reads anew.
const kept = new Map<string, Message>();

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

// Living is the widget of a module in its card, read once for all its sizes and kept fresh by its topics; the card's
// size picks the roles it is laid by, so a card that grows reads nothing again. Until a read comes it shows unread.
export function Living({ project, size, unread }: { project: string; size?: string; unread?: ReactNode }) {
  const lang = useTranslation().i18n.language;
  const key = lang + ' ' + project;
  const [store] = useState(() => put(new Store(), kept.get(key)));
  const [read, setRead] = useState(() => kept.has(key));
  useEffect(() => {
    put(store, kept.get(key));
    setRead(kept.has(key));
    return liveRead<Message>('deck.widget_get', { project }, (m) => { kept.set(key, m); put(store, m); setRead(true); }, undefined, widgetTopics);
  }, [key, project, store]);
  return (
    <div className={s.living} data-widget-of={project}>
      {!read && <div className={s.unread} data-widget-unread>{unread}</div>}
      <WidgetSize.Provider value={size}>
        <ProtocolView store={store} host={host} />
      </WidgetSize.Provider>
    </div>
  );
}
