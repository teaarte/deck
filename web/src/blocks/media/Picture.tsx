import { useState } from 'react';
import { Alert, Image, Loader, UnstyledButton } from '@mantine/core';
import { type Item } from './kinds';
import { Lightbox } from './Lightbox';
import { useBlob } from './useBlob';

// Picture is a thumbnail that opens the picture in full in the lightbox; a wide one takes the width of its column. It
// shows the light copy in its own proportions while the picture itself is read only to be opened.
export function Picture({ it, wide }: { it: Item; wide?: boolean }) {
  const [at, setAt] = useState<number | null>(null);
  const light = it.thumb;
  const { src, error } = useBlob(light ? undefined : it.url, it.type);
  if (error) return <Alert color="red" p="xs">{error}</Alert>;
  const shown = light ?? src;
  if (!shown) return <Loader size="xs" />;
  const ratio = it.width && it.height ? `${it.width} / ${it.height}` : undefined;
  return (
    <>
      <UnstyledButton onClick={() => setAt(0)} data-media="image">
        <Image src={shown} alt={it.title || it.name} h={wide ? 'auto' : 'calc(var(--deck-control-sm) * 5)'} mah={wide ? '70vh' : undefined} fit={wide ? 'contain' : 'cover'}
          style={{ aspectRatio: wide ? ratio : undefined, background: it.color, borderRadius: 'var(--mantine-radius-sm)' }} />
      </UnstyledButton>
      <Lightbox items={[it]} at={at} onAt={setAt} />
    </>
  );
}
