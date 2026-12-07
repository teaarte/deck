import type { Message, Skin } from '../src/lib/protocol.gen';

// SKINS are the looks the fixture widget wears by the page's widget param: its own skin, none, or a broken one.
const SKINS: Record<string, Skin | undefined> = {
  own: {
    look: { fill: 'rgba(20, 40, 110, 0.85)', border: '#8fb4ff', glow: 0.6, float: 0.5, blur: 0.3, reflection: 0.5, particles: 0.4 },
    states: { busy: { glow: 1 } },
  },
  none: undefined,
  broken: { look: { fill: 'no color', glow: 3 } },
};

// fixture is a widget node of the protocol with a value of every type of out, a field it takes back and a button.
export function fixture(skin: string): Message {
  return {
    version: 'deck/1',
    root: 'w',
    nodes: {
      w: {
        id: 'w', kind: 'widget', title: 'Reading',
        widget: {
          sizes: ['1x1', '2x2'],
          out: [
            { name: 'items', type: 'number' },
            { name: 'names', type: 'array', items: { name: 'name', type: 'string' } },
            { name: 'trend', series: true },
            { name: 'done', type: 'boolean' },
            { name: 'at', type: 'string', format: 'date-time' },
            { name: 'state', type: 'string', enum: ['idle', 'busy'] },
          ],
          in: { type: 'object', properties: { note: { type: 'string' } } },
          actions: [{ verb: 'call', label: 'Tell', command: 'web.tell', params: {} }],
          roles: { '2x2': { items: 'lead', names: 'line', trend: 'line', done: 'line', at: 'line', state: 'line', note: 'line', Tell: 'button' } },
          ...(SKINS[skin] ? { skin: SKINS[skin] } : {}),
        },
      },
    },
    data: {
      w: {
        state: 'ready',
        value: {
          items: 42, names: ['alpha', 'beta'], trend: { label: 'week', values: [3, 5, 4, 8, 6] }, done: true,
          at: '2026-12-07T10:00:00Z', state: 'busy',
        },
      },
    },
  };
}
