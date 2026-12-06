import './bench.css';

// ?n=<cards> draws that many living cards on one Pixi canvas under an HTML grid.
const n = Number(new URLSearchParams(location.search).get('n') ?? 20);
const accents = ['#ff4f9a', '#38c6ff', '#8a5cff', '#ffb547', '#3ee08f'];

// gpu names what draws WebGL in this browser: SwiftShader, another software path, or a GPU.
const gpu = (): string => {
  const gl = document.createElement('canvas').getContext('webgl2') ?? document.createElement('canvas').getContext('webgl');
  if (!gl) return 'no WebGL';
  const info = gl.getExtension('WEBGL_debug_renderer_info');
  const name = String(info ? gl.getParameter(info.UNMASKED_RENDERER_WEBGL) : gl.getParameter(gl.RENDERER));
  gl.getExtension('WEBGL_lose_context')?.loseContext();
  return name;
};

// measure reads requestAnimationFrame frame times for ms after a second of warm-up.
const measure = (ms: number) =>
  new Promise<{ frames: number; median: number; p95: number; fps: number }>((done) => {
    const times: number[] = [];
    let last = 0;
    let start = 0;
    const tick = (now: number) => {
      if (!start) start = now;
      if (now - start > 1000) {
        if (last) times.push(now - last);
        if (now - start > 1000 + ms) {
          const sorted = [...times].sort((a, b) => a - b);
          const at = (p: number) => sorted[Math.min(sorted.length - 1, Math.floor(p * sorted.length))];
          const sum = times.reduce((a, b) => a + b, 0);
          done({ frames: times.length, median: at(0.5), p95: at(0.95), fps: (times.length * 1000) / sum });
          return;
        }
      }
      last = now;
      requestAnimationFrame(tick);
    };
    requestAnimationFrame(tick);
  });

// contexts opens WebGL2 contexts one by one and says how many the browser keeps before it loses the oldest.
const contexts = async (tries: number) => {
  let lost = 0;
  const kept: unknown[] = [];
  for (let i = 0; i < tries; i++) {
    const c = document.createElement('canvas');
    c.addEventListener('webglcontextlost', () => lost++);
    const gl = c.getContext('webgl2');
    if (!gl) break;
    gl.clear(gl.COLOR_BUFFER_BIT);
    kept.push(gl);
    await new Promise((r) => setTimeout(r, 20));
  }
  await new Promise((r) => setTimeout(r, 200));
  return { tried: kept.length, lost, limit: lost ? kept.length - lost : null };
};

const grid = document.getElementById('grid')!;
const cols = Math.ceil(Math.sqrt(n * 1.6));
grid.style.gridTemplateColumns = `repeat(${cols}, 1fr)`;
grid.style.gridTemplateRows = `repeat(${Math.ceil(n / cols)}, 1fr)`;
const cells = Array.from({ length: n }, (_, i) => {
  const cell = document.createElement('div');
  cell.className = 'cell';
  cell.innerHTML = `<span>Card ${i + 1}</span><b>${(i * 37) % 100}%</b>`;
  grid.append(cell);
  return cell;
});

const w = window as unknown as Record<string, unknown>;
w.measure = measure;
w.contexts = contexts;

(async () => {
  try {
    const { draw } = await import('./canvas');
    const drawn = await draw(grid, cells, accents);
    w.shown = { cards: n, renderer: drawn.renderer, gpu: gpu() };
    w.still = drawn.still;
    document.body.dataset.ready = '';
  } catch (e) {
    document.body.dataset.error = String(e);
  }
})();
