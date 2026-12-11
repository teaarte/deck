import { still } from './still';
import { ease, motion, type Pace } from './tokens';

// The one animator of the client: a part comes, goes or moves by transform and opacity on the theme's motion tokens,
// and stands still while motion/still.ts holds. spec: QUA-018
export type Kind = 'fade' | 'rise' | 'scale';

const away: Record<Kind, Keyframe> = {
  fade: { opacity: 0 },
  rise: { opacity: 0, transform: 'translateY(8px)' },
  scale: { opacity: 0, transform: 'scale(0.96)' },
};
// here is where a kind comes to: the same properties at rest.
const here = (kind: Kind): Keyframe => ('transform' in away[kind] ? { opacity: 1, transform: 'none' } : { opacity: 1 });

const run = (el: Element, frames: Keyframe[], pace: Pace, fill?: FillMode) =>
  el.animate(frames, { duration: motion(pace), easing: ease('out'), fill });

// play moves the element through frames of transform, opacity or clip-path; held keeps the last frame until cancelled.
export function play(el: Element, frames: Keyframe[], pace: Pace = 'move', held = false): Animation | undefined {
  return still() ? undefined : run(el, frames, pace, held ? 'forwards' : undefined);
}

// enter shows the element coming in; undefined when held still.
export function enter(el: Element, kind: Kind = 'fade', pace: Pace = 'base'): Animation | undefined {
  return still() ? undefined : run(el, [away[kind], here(kind)], pace);
}

// leave shows the element going and resolves once it is gone; at once when held still.
export async function leave(el: Element, kind: Kind = 'fade', pace: Pace = 'base'): Promise<void> {
  if (still()) return;
  await run(el, [here(kind), away[kind]], pace, 'forwards').finished.catch(() => undefined);
}

// flip moves the element from the box it had to where it stands now by a transform alone, so nothing lays out again
// while it moves; undefined when held still or nothing moved.
export function flip(el: Element, from: DOMRect, pace: Pace = 'move'): Animation | undefined {
  const to = el.getBoundingClientRect();
  if (still() || !to.width || !to.height) return undefined;
  const dx = from.left - to.left, dy = from.top - to.top, sx = from.width / to.width, sy = from.height / to.height;
  if (Math.abs(dx) < 1 && Math.abs(dy) < 1 && Math.abs(sx - 1) < 0.01 && Math.abs(sy - 1) < 0.01) return undefined;
  const origin = (el as HTMLElement).style.transformOrigin;
  (el as HTMLElement).style.transformOrigin = 'top left';
  const a = run(el, [{ transform: `translate(${dx}px, ${dy}px) scale(${sx}, ${sy})` }, { transform: 'none' }], pace);
  const done = () => { (el as HTMLElement).style.transformOrigin = origin; };
  a.finished.then(done, done);
  return a;
}

// Box is an element's size and corners as it stands.
type Box = { w: number; h: number; round: string };
const boxOf = (el: Element): Box => {
  const r = el.getBoundingClientRect();
  return { w: r.width, h: r.height, round: getComputedStyle(el).borderTopLeftRadius };
};
const frame = (b: Box): Keyframe => ({ width: `${b.w}px`, height: `${b.h}px`, borderRadius: b.round });
const near = (a: Box, b: Box) => Math.abs(a.w - b.w) < 1 && Math.abs(a.h - b.h) < 1 && a.round === b.round;
// rest is the box an element morphed to last; its next morph starts there.
const rest = new WeakMap<Element, Box>();

// morph moves an element's size and corners on the spring from the box of its last call to the box it stands in now,
// laid out each frame so what it holds flows in it; a call while it moves turns that one move toward the new box.
export function morph(el: Element): void {
  const run = el.getAnimations().find((x) => x.id === 'morph');
  const effect = run?.effect instanceof KeyframeEffect ? run.effect : undefined;
  const from = run ? boxOf(el) : rest.get(el);
  const kept = effect?.getKeyframes();
  effect?.setKeyframes([]);
  const to = boxOf(el);
  const aim = rest.get(el);
  rest.set(el, to);
  if (!from || still()) return void run?.cancel();
  // The same aim keeps its move as it runs; a new one turns it from where it stands, on the clock anew.
  if (effect && kept && aim && near(aim, to)) return void effect.setKeyframes(kept);
  if (near(from, to)) return void run?.cancel();
  if (run && effect) {
    effect.setKeyframes([frame(from), frame(to)]);
    run.currentTime = 0;
    return;
  }
  let m: Animation;
  try {
    m = el.animate([frame(from), frame(to)], { id: 'morph', duration: motion('spring'), easing: ease('spring') });
  } catch {
    m = el.animate([frame(from), frame(to)], { id: 'morph', duration: motion('spring'), easing: ease('out') });
  }
  m.onfinish = () => morph(el);
}
