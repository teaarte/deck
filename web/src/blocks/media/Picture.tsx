import { useState } from 'react';
import { Alert, Image, Loader, UnstyledButton } from '@mantine/core';
import { Download } from './Download';
import { type Item } from './kinds';
import { useBlob } from './useBlob';
import { Window } from '../../ui/Window';

// Picture is a thumbnail that opens the picture in full; a wide one takes the width of its column. It shows the light
// copy in its own proportions while the picture itself is read only to be opened.
export function Picture({ it, wide }: { it: Item; wide?: boolean }) {
  const [open, setOpen] = useState(false);
  const light = it.thumb;
  const { src, error } = useBlob(light && !open ? undefined : it.url, it.type);
  if (error) return <Alert color="red" p="xs">{error}</Alert>;
  const shown = light ?? src;
  if (!shown) return <Loader size="xs" />;
  const ratio = it.width && it.height ? `${it.width} / ${it.height}` : undefined;
  return (
    <>
      <UnstyledButton onClick={() => setOpen(true)} data-media="image">
        <Image src={shown} alt={it.title || it.name} h={wide ? 'auto' : 160} mah={wide ? '70vh' : undefined} fit={wide ? 'contain' : 'cover'}
          style={{ aspectRatio: wide ? ratio : undefined, background: it.color, borderRadius: 'var(--mantine-radius-sm)' }} />
      </UnstyledButton>
      <Window opened={open} onClose={() => setOpen(false)} width="full" title={it.title || it.name} foot={<Download it={it} />}>
        {src ? <Image src={src} alt={it.title || it.name} mah="70dvh" fit="contain" data-media-full /> : <Loader size="xs" />}
      </Window>
    </>
  );
}
