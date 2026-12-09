import { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { liveRead } from './live';
import type { Action } from './catalog.gen';
import type { Message } from './protocol.gen';

// widgetParts are the values of a widget read by the name of its out; a read of changes gives only those they change.
export const widgetParts = <T>(m: Message): Partial<T> => ('root' in m ? (m.data[m.root]?.value ?? {}) as Partial<T> : {});

// widgetTopics are the topics the root of a widget names, after which it is read again.
export const widgetTopics = (m: Message) => ('root' in m ? (m.nodes[m.root]?.props as { topics?: string[] } | undefined)?.topics : undefined);

// widgetActions are the buttons deck gives a widget.
const widgetActions = (m: Message): Action[] => ('root' in m ? m.nodes[m.root]?.widget?.actions ?? [] : []);

// useDeckWidget is the value of one of deck's own widgets and its buttons, read in the owner's language and kept fresh
// by its topics.
export function useDeckWidget<T>(widget: string): { parts: Partial<T>; actions: Action[] } {
  const { i18n } = useTranslation();
  const [got, setGot] = useState<{ parts: Partial<T>; actions: Action[] }>({ parts: {}, actions: [] });
  useEffect(() => liveRead<Message>('deck.widget_get', { widget },
    (m) => setGot({ parts: widgetParts<T>(m), actions: widgetActions(m) }), undefined, widgetTopics), [widget, i18n.language]);
  return got;
}
