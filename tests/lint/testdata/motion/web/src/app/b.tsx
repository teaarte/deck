el.animate(frames, { duration: motion('move'), easing: ease('out') });
el.animate(frames, { duration: 260, easing: 'cubic-bezier(0.2, 0.8, 0.2, 1)' });
const style = { transition: 'opacity 200ms' };
const STILL = { transitionProps: { duration: 0 } };
setTimeout(done, 300);
import { ease, motion } from '../motion/tokens';
