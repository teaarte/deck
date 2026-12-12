import { useContext, useEffect, useState } from 'react';
import { Skeleton, Stack } from '@mantine/core';
import { InWindow } from './Window';

// Pending is the shape of what loads, in lines of the theme's skeleton, shown only once the wait is long enough to
// notice, so a quick load does not blink; in a window at once, so the window opens in its body's shape.
export function Pending({ text, lines = 3, after }: { text?: string; lines?: number; after?: number }) {
  const inWindow = useContext(InWindow);
  const wait = after ?? (inWindow ? 0 : 300);
  const [shown, setShown] = useState(wait <= 0);
  useEffect(() => {
    if (wait <= 0) {
      setShown(true);
      return;
    }
    const timer = setTimeout(() => setShown(true), wait);
    return () => clearTimeout(timer);
  }, [wait]);
  // What waits less than a glance shows nothing yet, but says it waits, so deck's own shot waits for it too.
  if (!shown) return <span hidden data-awaits />;
  const last = lines - 1;
  return (
    <Stack gap="xs" aria-busy aria-label={text} data-pending>
      {Array.from({ length: lines }, (_, i) => <Skeleton key={i} height="var(--mantine-spacing-sm)" width={i === last ? '60%' : '100%'} />)}
    </Stack>
  );
}
