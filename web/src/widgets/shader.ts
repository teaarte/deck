import { useEffect, useRef, useState, type RefObject } from 'react';
import { paint } from '../engine/materials';

// limits of the shader frames a page holds: how many draw at once (16 measured before the context limit), and how
// long a frame may stay silent while it loads, compiles or draws before it is dropped for the skin's level 1.
export const limits = { frames: 16, loadMs: 5000, compileMs: 2250, frameMs: 1000 };

let live = 0;

// Uniforms are the values of a widget a shader reads beside its time, size, pointer and the theme's accent.
export type Uniforms = { state: number; value01: number };

// Shown is where a widget's shader stands: none, loading, drawing, or off with why, worn as level 1 of its skin.
// ms is how long after the shader was handed over it was dropped.
export type Shown = { at: 'none' | 'loading' | 'drawing' | 'off'; why?: string; ms?: number };

const still = () => matchMedia('(prefers-reduced-motion: reduce)').matches;

// accentOf is the theme's accent as the widget wears it, each channel from 0 to 1.
function accentOf(el: HTMLElement): [number, number, number] {
  const p = paint(getComputedStyle(el).getPropertyValue('--mantine-primary-color-filled').trim());
  const c = p?.color ?? 0x808080;
  return [(c >> 16) / 255, ((c >> 8) & 255) / 255, (c & 255) / 255];
}

// useShader puts a skin's shader in a sandboxed frame of deck's second origin under the widget's text, and drops the
// frame when it is refused, lost or silent past its limit, or when the page holds its most frames already.
export function useShader(host: RefObject<HTMLElement | null>, source: string | undefined, u: Uniforms): Shown {
  const [shown, setShown] = useState<Shown>({ at: 'none' });
  const frame = useRef<HTMLIFrameElement | null>(null);
  const latest = useRef(u);
  latest.current = u;

  useEffect(() => {
    const el = host.current;
    if (!source || !el) return setShown({ at: 'none' });
    if (live >= limits.frames) return setShown({ at: 'off', why: 'too many frames' });
    live++;
    const f = document.createElement('iframe');
    f.setAttribute('sandbox', 'allow-scripts');
    f.setAttribute('aria-hidden', 'true');
    f.tabIndex = -1;
    f.dataset.shader = '';
    f.style.cssText = 'position:absolute;inset:0;width:100%;height:100%;border:0;z-index:-1;pointer-events:none;border-radius:var(--engine-radius)';
    frame.current = f;
    let stage: 'loading' | 'compiling' | 'drawing' | 'off' = 'loading';
    let seen = performance.now();
    let handed = 0;
    let shownAway = false;
    const drop = (why: string) => {
      if (stage === 'off') return;
      stage = 'off';
      f.remove();
      live--;
      frame.current = null;
      setShown({ at: 'off', why, ms: handed ? Math.round(performance.now() - handed) : undefined });
    };
    const onMessage = (e: MessageEvent) => {
      if (e.source !== f.contentWindow || e.origin !== 'null' || stage === 'off') return;
      const m = (e.data ?? {}) as { kind?: string; reason?: string };
      seen = performance.now();
      if (m.kind === 'ready' && stage === 'loading') {
        stage = 'compiling';
        handed = performance.now();
        f.contentWindow!.postMessage({ kind: 'start', source, still: still(), accent: accentOf(el), ...latest.current }, '*');
      } else if (m.kind === 'compiled' && stage === 'compiling') {
        stage = 'drawing';
        setShown({ at: 'drawing' });
      } else if (m.kind === 'refused') drop(String(m.reason ?? 'refused'));
    };
    // A frame out of sight or on a hidden page draws nothing, so its silence there is no fault.
    const seenAgain = () => (seen = performance.now());
    const watch = new IntersectionObserver(([x]) => {
      shownAway = !x?.isIntersecting;
      seenAgain();
    });
    watch.observe(el);
    document.addEventListener('visibilitychange', seenAgain);
    const tick = setInterval(() => {
      if (document.hidden || shownAway) return;
      const quiet = performance.now() - seen;
      if (stage === 'loading' && quiet > limits.loadMs) drop('no answer');
      else if (stage === 'compiling' && quiet > limits.compileMs) drop('compile too slow');
      else if (stage === 'drawing' && quiet > limits.frameMs) drop('too slow');
    }, 100);
    const point = (e: PointerEvent) => {
      const r = el.getBoundingClientRect();
      if (stage === 'drawing' && r.width && r.height) {
        f.contentWindow?.postMessage({ pointer: [(e.clientX - r.left) / r.width, 1 - (e.clientY - r.top) / r.height] }, '*');
      }
    };
    el.addEventListener('pointermove', point);
    addEventListener('message', onMessage);
    setShown({ at: 'loading' });
    el.prepend(f);
    f.src = '/shader';
    return () => {
      clearInterval(tick);
      watch.disconnect();
      document.removeEventListener('visibilitychange', seenAgain);
      el.removeEventListener('pointermove', point);
      removeEventListener('message', onMessage);
      drop('gone');
    };
  }, [source, host]);

  useEffect(() => {
    if (host.current) frame.current?.contentWindow?.postMessage({ accent: accentOf(host.current), state: u.state, value01: u.value01 }, '*');
  }, [host, u.state, u.value01]);
  return shown;
}
