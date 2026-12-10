import { createStore, useStore } from '../lib/store';

// The one switch of reduced motion: the look's motion off or the system's reduced motion. spec: QUA-018
const system = matchMedia('(prefers-reduced-motion: reduce)');
let kept = true;
const off = createStore(system.matches);

// mark sets the root's mark, which base.css stops every animation by, and tells the followers.
function mark() {
  const now = !kept || system.matches;
  document.documentElement.dataset.deckMotion = now ? 'off' : 'on';
  if (off.get() !== now) off.set(now);
}
system.addEventListener('change', mark);

// keepMotion is the look's motion of this device.
export function keepMotion(on: boolean) {
  kept = on;
  mark();
}

// still says the client moves nothing now; useStill draws again when that changes.
export const still = () => off.get();
export const useStill = () => useStore(off);
