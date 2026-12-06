import './bench.css';

// The host of skin shaders: N sandboxed frames of the second origin (?side=), each given one shader. The host holds
// the limits: a frame that does not answer in time or stops finishing frames is dropped for the level-1 skin.
const side = new URLSearchParams(location.search).get('side') ?? '';
const limits = { chars: 8192, compileMs: 2000, frameMs: 1000, loadMs: 5000 };

const glow = `void main() {
  vec2 uv = gl_FragCoord.xy / u_size;
  vec2 q = abs(uv - 0.5) * 2.0;
  float glow = smoothstep(1.0, 0.6, max(q.x, q.y)) * (0.6 + 0.4 * sin(u_time * 2.0 + uv.x * 6.0));
  float bar = step(uv.x, u_value01) * step(uv.y, 0.08);
  float shine = smoothstep(0.08, 0.0, abs(uv.x - fract(u_time * 0.3) - uv.y * 0.3));
  vec3 c = u_accent * glow + vec3(shine * 0.3) + u_accent * bar;
  c += 0.1 * smoothstep(0.2, 0.0, distance(uv, u_pointer));
  color = vec4(c * (0.7 + 0.3 * u_state), 1.0);
}`;
// big is a valid shader just under the source limit, to time the longest compile a skin may ask for.
const big = (() => {
  const lines = ['void main() {', '  vec2 uv = gl_FragCoord.xy / u_size;', '  float c = 0.0;'];
  const end = ['  color = vec4(u_accent * c, 1.0);', '}'];
  const size = () => [...lines, ...end].join('\n').length;
  for (let k = 1; ; k++) {
    const line = `  c += sin(uv.x * ${k}.0 + u_time) * cos(uv.y * ${k}.0) * 0.004;`;
    if (size() + line.length + 1 > limits.chars) break;
    lines.push(line);
  }
  return [...lines, ...end].join('\n');
})();
const skins: Record<string, string> = {
  glow,
  big,
  long: `${big}\n// ${'x'.repeat(limits.chars)}`,
  broken: 'void main() {\n  color = vec4(missing, 1.0);\n}',
  loop: `void main() {
  float x = 0.0;
  for (;;) { x += u_time + 1.0; if (x < 0.0) break; }
  color = vec4(u_accent * fract(x), 1.0);
}`,
};
const accents: [number, number, number][] = [[1, 0.31, 0.6], [0.22, 0.78, 1], [0.54, 0.36, 1], [1, 0.71, 0.28], [0.24, 0.88, 0.56]];

// The engine's one context stands beside the frames: it clears every frame and says whether the browser took it.
const engine = document.createElement('canvas');
engine.dataset.benchCanvas = '';
engine.width = 64;
engine.height = 64;
document.body.prepend(engine);
const egl = engine.getContext('webgl2')!;
let engineLost = false;
engine.addEventListener('webglcontextlost', () => (engineLost = true));
const clear = (now: number) => {
  egl.clearColor(0.06, 0.07, 0.12 + 0.02 * Math.sin(now / 500), 1);
  egl.clear(egl.COLOR_BUFFER_BIT);
  requestAnimationFrame(clear);
};
requestAnimationFrame(clear);

type Shown = {
  state: 'loading' | 'ready' | 'compiling' | 'drawing' | 'refused' | 'dropped' | 'lost';
  reason?: string;
  net?: string;
  compileMs?: number;
  firstMs?: number;
  frames: number;
  log?: string;
  droppedAfterMs?: number;
};

const grid = document.getElementById('grid')!;
const stats = (xs: number[]) => {
  const s = [...xs].sort((a, b) => a - b);
  const at = (p: number) => s[Math.min(s.length - 1, Math.floor(p * s.length))] ?? 0;
  return { median: at(0.5), p95: at(0.95), max: s[s.length - 1] ?? 0 };
};

// run puts n frames with one skin on the page for ms and says what each frame did and how the page itself fared.
const run = ({ n, skin, ms }: { n: number; skin: string; ms: number }) =>
  new Promise((done) => {
    grid.replaceChildren();
    const cols = Math.ceil(Math.sqrt(n * 1.6));
    grid.style.gridTemplateColumns = `repeat(${cols}, 1fr)`;
    grid.style.gridTemplateRows = `repeat(${Math.ceil(n / cols)}, 1fr)`;
    const t0 = performance.now();
    const frames = Array.from({ length: n }, (_, i) => {
      const cell = document.createElement('div');
      cell.className = 'cell';
      const frame = document.createElement('iframe');
      frame.setAttribute('sandbox', 'allow-scripts');
      frame.style.cssText = 'position:absolute;inset:0;width:100%;height:100%;border:0';
      frame.src = `${side}/frame.html`;
      cell.style.position = 'relative';
      cell.append(frame);
      grid.append(cell);
      const shown: Shown = { state: 'loading', frames: 0 };
      return { cell, frame, shown, since: t0, seen: t0, accent: accents[i % accents.length] };
    });
    // drop takes the frame away, its context with it, and leaves the cell to the level-1 skin.
    const drop = (f: (typeof frames)[number], reason: string) => {
      f.shown.state = 'dropped';
      f.shown.reason = reason;
      f.shown.droppedAfterMs = performance.now() - f.since;
      f.frame.remove();
      f.cell.dataset.level = '1';
      f.cell.style.background = `rgb(${f.accent.map((c) => Math.round(c * 255)).join(',')})`;
    };
    const onMessage = (e: MessageEvent) => {
      const f = frames.find((x) => x.frame.contentWindow === e.source);
      if (!f || e.origin !== 'null') return;
      const m = e.data as Record<string, unknown>;
      const now = performance.now();
      if (m.kind === 'error') return void (f.shown.log = `${f.shown.log ?? ''} ${JSON.stringify(m)}`.slice(-400));
      f.seen = now;
      if (m.kind === 'ready') {
        f.shown.state = 'compiling';
        f.shown.net = String(m.net);
        f.since = now;
        f.frame.contentWindow!.postMessage({ source: skins[skin], ...limits, accent: f.accent, value01: 0.6, state: 1 }, '*');
      } else if (m.kind === 'compiled') {
        f.shown.state = 'drawing';
        f.shown.compileMs = Number(m.ms);
        f.since = now;
      } else if (m.kind === 'first') f.shown.firstMs = Number(m.ms);
      else if (m.kind === 'tick') f.shown.frames = Number(m.frames);
      else if (m.kind === 'refused') {
        Object.assign(f.shown, { state: 'refused', reason: m.reason, compileMs: m.ms, log: m.log });
        f.frame.remove();
      } else if (m.kind === 'lost') f.shown.state = 'lost';
    };
    addEventListener('message', onMessage);
    // The watchdog: no answer to the source in the compile limit, or no finished frame in the frame limit, drops it.
    let late = 0;
    let last = performance.now();
    const watch = setInterval(() => {
      const now = performance.now();
      late = Math.max(late, now - last - 50);
      last = now;
      for (const f of frames) {
        const s = f.shown.state;
        if (s === 'loading' && now - f.since > limits.loadMs) drop(f, 'no answer');
        else if (s === 'compiling' && now - f.since > limits.compileMs + 250) drop(f, 'compile timeout');
        else if (s === 'drawing' && now - Math.max(f.since, f.seen) > limits.frameMs) drop(f, 'frame timeout');
      }
    }, 50);
    const gaps: number[] = [];
    let prev = 0;
    let measuring = true;
    const tick = (now: number) => {
      if (prev) gaps.push(now - prev);
      prev = now;
      if (measuring) requestAnimationFrame(tick);
    };
    requestAnimationFrame(tick);
    setTimeout(() => {
      measuring = false;
      clearInterval(watch);
      removeEventListener('message', onMessage);
      const each = frames.map((f) => ({
        ...f.shown,
        fps: f.shown.state === 'drawing' ? Math.round((f.shown.frames * 10000) / (performance.now() - f.since)) / 10 : 0,
      }));
      const count: Record<string, number> = {};
      for (const f of each) count[f.state] = (count[f.state] ?? 0) + 1;
      const drawing = each.filter((f) => f.state === 'drawing');
      done({
        n,
        skin,
        chars: skins[skin].length,
        count,
        frameFps: drawing.length ? Math.round((drawing.reduce((a, f) => a + f.fps, 0) / drawing.length) * 10) / 10 : 0,
        host: { raf: stats(gaps), intervalLateMax: Math.round(late) },
        engineLost,
        frames: each,
      });
    }, ms);
  });

const w = window as unknown as Record<string, unknown>;
w.run = run;
w.limits = limits;
const info = egl.getExtension('WEBGL_debug_renderer_info');
w.gpu = String(info ? egl.getParameter(info.UNMASKED_RENDERER_WEBGL) : egl.getParameter(egl.RENDERER));
document.body.dataset.ready = '';
