import '@mantine/core/styles.css';
import '../src/lib/i18n';
import { createRoot } from 'react-dom/client';
import { MantineProvider } from '@mantine/core';
import { call } from '../src/lib/api';
import type { Message } from '../src/lib/protocol.gen';
import { startEngine } from '../src/engine/engine';
import { ProtocolView } from '../src/protocol/ProtocolView';
import { Store } from '../src/protocol/store';
import type { ScreenHost } from '../src/screen/port';
import { run } from '../src/screen/press';
import { WidgetSize } from '../src/widgets/WidgetView';
import { fixture } from './widget';

// A screen of deck drawn by the protocol's adapter alone, with deck's registry and engine and none of deck's shell;
// widget=own|none|broken draws the fixture widget in that skin instead.
const q = new URLSearchParams(location.search);
const heard: unknown[] = [];
const shown = document.createElement('pre');
shown.setAttribute('data-foreign-heard', '');
document.body.append(shown);
const hear = (x: unknown) => {
  heard.push(x);
  shown.textContent = JSON.stringify(heard);
};
const input = { screen: q.get('screen'), ...(q.get('project') ? { project: q.get('project') } : {}) };
const store = new Store();
const read = async (extra: Record<string, unknown> = {}) => {
  const ticket = store.ticket();
  try {
    store.apply(await call<Message[]>('deck.screen_get', { ...input, ...extra }), ticket);
  } catch (e) {
    document.body.setAttribute('data-foreign-error', String(e));
  }
};
// The page answers a press by running it and the read of an opened dialog or a tab shown with the messages deck gives.
const host: ScreenHost = {
  press: (action, key) => {
    hear({ press: action });
    return run(action, key);
  },
  read: (block, kind, c = {}) => {
    hear({ read: kind, block, ...c });
    if (kind === 'dialog') void read({ block, state: { dialog: String(c.dialog ?? '') } });
    if (kind === 'tab') void read({ block, state: { [String(c.param)]: String(c.key ?? '') } });
  },
};
const widget = q.get('widget');
if (widget) store.apply([fixture(widget)], store.ticket());
else await read();
startEngine();
createRoot(document.getElementById('root')!).render(
  <MantineProvider>
    <WidgetSize.Provider value={q.get('size') ?? undefined}>
      <div data-foreign style={widget ? { width: 360, height: 360, margin: 40 } : undefined}><ProtocolView store={store} host={host} /></div>
    </WidgetSize.Provider>
  </MantineProvider>,
);
