import type { Message, Skin } from '../src/lib/protocol.gen';

const OWN: Skin = {
  look: { glow: 0.6, particles: 0.4 },
  states: { busy: { glow: 1 } },
};

// LAYER is a picture of 2x2 pixels: red, green, blue and white.
const LAYER = 'data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAIAAAACCAIAAAD91JpzAAAAEklEQVR4nGP4z8DAAMIM/4EAAB/uBfsL2WiLAAAAAElFTkSuQmCC';

// SKINS are the looks the fixture widget wears by the page's widget param: its own skin, none, a broken one, its own
// with deck's picture for 2x2, and its own with a shader that draws, one that loops and one that does not compile.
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
  broken: { look: { glow: 3 } },
};

// fixture is a widget node of the protocol with a stat, a list, a chart and a button, its blocks as its children.
export function fixture(skin: string): Message {
  return {
    version: 'deck/1',
    root: 'w',
    nodes: {
      w: {
        id: 'w', kind: 'widget', title: 'Reading', children: ['b0', 'b1', 'b2', 'b3'],
        widget: { sizes: ['1x1', '2x2'], ...(SKINS[skin] ? { skin: SKINS[skin] } : {}) },
      },
      b0: { id: 'b0', kind: 'stat', title: 'Items', props: {} },
      b1: { id: 'b1', kind: 'list', title: 'Names', props: {} },
      b2: { id: 'b2', kind: 'chart', title: 'Week', props: {} },
      b3: { id: 'b3', kind: 'actions', props: {} },
    },
    data: {
      b0: { state: 'ready', value: 42 },
      b1: { state: 'ready', items: [{ id: 1, title: 'alpha' }, { id: 2, title: 'beta' }] },
      b2: { state: 'ready', value: { x: [1, 2, 3, 4, 5], series: [{ label: 'week', values: [3, 5, 4, 8, 6] }] } },
      b3: { state: 'ready', value: [{ verb: 'call', label: 'Tell', command: 'web.tell', params: {} }] },
    },
  };
}
