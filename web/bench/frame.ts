// The frame of one skin shader: WebGL2, GLSL ES 3.0, the fixed uniforms only. It tells its parent what happened by
// postMessage and draws only while the GPU finishes its frames; the parent drops it when it falls silent.
type Start = { source: string; chars: number; compileMs: number; accent: [number, number, number]; value01: number; state: number };

const say = (m: Record<string, unknown>) => parent.postMessage(m, '*');
const canvas = document.querySelector('canvas')!;
document.body.style.margin = '0';
canvas.style.cssText = 'display:block;width:100vw;height:100vh';
canvas.width = innerWidth;
canvas.height = innerHeight;
canvas.addEventListener('webglcontextlost', () => say({ kind: 'lost' }));
const pointer = [0, 0];
addEventListener('pointermove', (e) => ((pointer[0] = e.clientX / innerWidth), (pointer[1] = 1 - e.clientY / innerHeight)));

const prelude = `#version 300 es
precision highp float;
uniform float u_time;
uniform vec2 u_size;
uniform vec3 u_accent;
uniform float u_state;
uniform float u_value01;
uniform vec2 u_pointer;
out vec4 color;
`;
const vertex = `#version 300 es
void main() {
  vec2 p = vec2(gl_VertexID == 1 ? 3.0 : -1.0, gl_VertexID == 2 ? 3.0 : -1.0);
  gl_Position = vec4(p, 0.0, 1.0);
}`;
// A skin brings only its main: no directives, no uniforms of its own, nothing to sample.
const banned = /#|\buniform\b|\bsampler\w*|\btexture\w*\s*\(/;

const start = (s: Start) => {
  if (typeof s.source !== 'string' || s.source.length > s.chars) return say({ kind: 'refused', reason: 'too long' });
  if (banned.test(s.source)) return say({ kind: 'refused', reason: 'not allowed' });
  const gl = canvas.getContext('webgl2', { antialias: false, powerPreference: 'low-power' });
  if (!gl) return say({ kind: 'refused', reason: 'no WebGL2' });
  const parallel = gl.getExtension('KHR_parallel_shader_compile');
  const t0 = performance.now();
  const shader = (type: number, text: string) => {
    const sh = gl.createShader(type)!;
    gl.shaderSource(sh, text);
    gl.compileShader(sh);
    return sh;
  };
  const fs = shader(gl.FRAGMENT_SHADER, prelude + s.source);
  const program = gl.createProgram()!;
  gl.attachShader(program, shader(gl.VERTEX_SHADER, vertex));
  gl.attachShader(program, fs);
  gl.linkProgram(program);

  const linked = () => {
    const ms = performance.now() - t0;
    if (!gl.getProgramParameter(program, gl.LINK_STATUS)) {
      const log = String(gl.getShaderInfoLog(fs) || gl.getProgramInfoLog(program)).slice(0, 300);
      gl.deleteProgram(program);
      return say({ kind: 'refused', reason: 'does not compile', ms, log });
    }
    say({ kind: 'compiled', ms, parallel: !!parallel });
    draw(program, gl);
  };
  // With the parallel compile the wait never blocks, so the compile limit holds inside the frame too.
  const poll = () => {
    if (gl.getProgramParameter(program, parallel!.COMPLETION_STATUS_KHR)) return linked();
    if (performance.now() - t0 > s.compileMs) {
      gl.deleteProgram(program);
      return say({ kind: 'refused', reason: 'compile too slow', ms: performance.now() - t0 });
    }
    setTimeout(poll, 5);
  };
  if (parallel) poll();
  else linked();

  function draw(p: WebGLProgram, gl: WebGL2RenderingContext) {
    gl.useProgram(p);
    const at = (n: string) => gl.getUniformLocation(p, n);
    const [time, size, accent, state, value, point] = ['u_time', 'u_size', 'u_accent', 'u_state', 'u_value01', 'u_pointer'].map(at);
    let fence: WebGLSync | null = null;
    let done = 0;
    let told = 0;
    const began = performance.now();
    const frame = (now: number) => {
      if (gl.isContextLost()) return;
      requestAnimationFrame(frame);
      if (fence) {
        const status = gl.clientWaitSync(fence, 0, 0);
        if (status === gl.TIMEOUT_EXPIRED || status === gl.WAIT_FAILED) return;
        gl.deleteSync(fence);
        done++;
        if (done === 1) say({ kind: 'first', ms: performance.now() - began });
        if (now - told > 100) ((told = now), say({ kind: 'tick', frames: done }));
      }
      gl.viewport(0, 0, canvas.width, canvas.height);
      gl.uniform1f(time, (now - began) / 1000);
      gl.uniform2f(size, canvas.width, canvas.height);
      gl.uniform3f(accent, ...s.accent);
      gl.uniform1f(state, s.state);
      gl.uniform1f(value, s.value01);
      gl.uniform2f(point, pointer[0], pointer[1]);
      gl.drawArrays(gl.TRIANGLES, 0, 3);
      fence = gl.fenceSync(gl.SYNC_GPU_COMMANDS_COMPLETE, 0);
      gl.flush();
    };
    requestAnimationFrame(frame);
  }
};

addEventListener('error', (e) => say({ kind: 'error', message: String(e.message) }));
// The CSP has connect-src 'none': a fetch of the frame's own origin must fail.
fetch(location.href)
  .then(() => 'open', () => 'blocked')
  .then((net) => say({ kind: 'ready', net }));
addEventListener('message', (e) => {
  if (e.source === parent) start(e.data as Start);
});
