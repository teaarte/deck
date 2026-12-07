import type { Message, Skin } from '../src/lib/protocol.gen';

const OWN: Skin = {
  look: { fill: 'rgba(20, 40, 110, 0.85)', border: '#8fb4ff', glow: 0.6, float: 0.5, blur: 0.3, reflection: 0.5, particles: 0.4 },
  states: { busy: { glow: 1 } },
};

// LAYER is a picture of 2x2 pixels: red, green, blue and white.
const LAYER = 'data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAIAAAACCAIAAAD91JpzAAAAEklEQVR4nGP4z8DAAMIM/4EAAB/uBfsL2WiLAAAAAElFTkSuQmCC';

// SKINS are the looks the fixture widget wears by the page's widget param: its own skin, none, a broken one, its own
// with a picture for 2x2, and its own with a shader that draws, one that loops and one that does not compile.
const SKINS: Record<string, Skin | undefined> = {
  own: OWN,
  layered: { ...OWN, layers: [{ size: '2x2', picture: LAYER }] },
  shader: {
    ...OWN,
    shader: `void main() {
  vec2 uv = gl_FragCoord.xy / u_size;
  float a = 0.0;
  for (int i = 0; i < 4; i++) { a += 0.1 * sin(u_time + uv.x * float(i + 1)); }
  color = vec4(u_accent * (0.5 + a) * (0.7 + 0.3 * u_state), 0.5 * u_value01);
}`,
  },
  loop: {
    ...OWN,
    shader: `void main() {
  float x = 0.0;
  for (;;) { x += u_time + 1.0; if (x < 0.0) break; }
  color = vec4(u_accent * fract(x), 1.0);
}`,
  },
  uncompiled: { ...OWN, shader: 'void main() {\n  color = vec4(missing, 1.0);\n}' },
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
