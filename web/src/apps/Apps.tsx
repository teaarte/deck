import { memo, startTransition, useLayoutEffect, useRef, useState } from 'react';
import { settled } from '../app/router';
import { Desk, HIDDEN } from './Desk';

// Apps hides or shows the desktop in the frame's own draw by its root alone; the cards follow once the move is over,
// so a move between the desktop and a module draws none of them.
export const Apps = memo(function Apps({ hidden = false }: { hidden?: boolean }) {
  const root = useRef<HTMLDivElement>(null);
  const [late, setLate] = useState(hidden);
  useLayoutEffect(() => {
    const el = root.current;
    if (!el) return;
    for (const [k, v] of Object.entries(HIDDEN)) el.style.setProperty(k.replace(/[A-Z]/g, (c) => '-' + c.toLowerCase()), hidden ? v : '');
    el.toggleAttribute('data-apps', !hidden);
    el.toggleAttribute('data-apps-hidden', hidden);
    if (hidden === late) return;
    return settled(() => startTransition(() => setLate(hidden)));
  }, [hidden, late]);
  return <Desk hidden={late} root={root} />;
});
