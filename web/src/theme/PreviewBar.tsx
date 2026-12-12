import { useEffect, useRef } from 'react';
import { Button, Group, Text } from '@mantine/core';
import { IconPalette } from '@tabler/icons-react';
import { useTranslation } from 'react-i18next';
import { usePlace } from '../app/router';
import { Failed } from '../ui/actions/Failed';
import { usePress } from '../ui/actions/usePress';
import { keepScheme } from './look';
import { glyph } from './scales';
import { endPreview, shot, usePreview, useWorn } from './worn';
import s from './preview.module.css';

// PreviewBar says the page wears a theme of a link, not the one in use: Use, once deck gives it, puts it on this deck and
// its scheme on this device; Leave ends it, as does a move to another screen; why Use failed shows under it.
export function PreviewBar() {
  const { t } = useTranslation();
  const preview = usePreview();
  const worn = useWorn();
  const { busy, send, error, clear } = usePress(worn.use ?? {});
  const route = usePlace();
  const at = useRef(`${route.project}/${route.screen}/${route.record}`);
  useEffect(() => {
    const now = `${route.project}/${route.screen}/${route.record}`;
    if (now !== at.current) endPreview();
    at.current = now;
  }, [route.project, route.screen, route.record]);
  if ((!preview.theme && !preview.scheme) || shot) return null;
  const use = async () => {
    const r = await send();
    if (!r || r.error) return;
    if (preview.scheme) keepScheme(preview.scheme);
    endPreview();
  };
  return (
    <Group className={s.bar} gap="sm" justify="center" wrap="wrap" role="status" data-preview-bar>
      <IconPalette {...glyph('sm')} />
      <Text size="sm" fw="var(--mantine-font-weight-medium)">{t('Preview of the theme “{{theme}}”', { theme: worn.title || preview.theme })}</Text>
      {worn.use && (
        <Failed error={error} onClose={clear}>
          <Button size="compact-sm" loading={busy} onClick={() => void use()} data-preview="use">{worn.use.label ?? t('Use')}</Button>
        </Failed>
      )}
      <Button size="compact-sm" variant="default" onClick={endPreview} data-preview="leave">{t('Leave')}</Button>
    </Group>
  );
}
