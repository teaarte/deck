import { useState, type CSSProperties, type ReactNode } from 'react';
import { Anchor, Text } from '@mantine/core';
import { useTranslation } from 'react-i18next';
import { failsLine, NavStatus } from '../app/NavStatus';
import { href, opens } from '../app/router';
import type { MenuEntry } from '../hooks/useMenu';
import { useCover } from '../lib/covers';
import { formatted, nameHash } from '../lib/format';
import s from './apps.module.css';

// hue is a color of a tile without a picture, the same for a name on every device.
export const hue = (name: string) => nameHash(name, 360);

// Tile is one card of the tiles: a link over it all, its picture fading in over its main color, and its words; a card
// of a living widget is the widget's surface, so it draws none of its own.
export function Tile({ to, title, cover, color, seed, plain, living, extra, children, data }: {
  to: string; title: string; cover?: string; color?: string; seed: string; plain?: boolean; living?: boolean;
  extra?: ReactNode; children: ReactNode; data?: Record<string, string>;
}) {
  const src = useCover(cover);
  const [shown, setShown] = useState(false);
  const style = { '--hue': hue(seed), ...(cover && color ? { '--cover-color': color } : {}) } as CSSProperties;
  return (
    <div className={s.card} data-card data-surface={living ? undefined : 'card'} data-app-tile data-plain={plain || undefined}
      data-living={living || undefined} data-cover={cover && !plain ? true : undefined}
      style={style} {...data}>
      {src && !plain && <img src={src} alt="" className={s.cover} data-shown={shown || undefined} onLoad={() => setShown(true)} data-cover-img />}
      {cover && !src && !plain && <span hidden data-awaits />}
      <a href={to} className={s.open} aria-label={title} data-app={seed} />
      {!plain && !living && <span className={s.shade} />}
      <span className={s.body}>{children}</span>
      {extra}
    </div>
  );
}

// StateLine is the line of a module's state on its card: what fails, waits and runs, how its runs fail, which links
// its Health when linked, what it does now or runs next, else that nothing is new. spec: SCR-026
export function StateLine({ m, linked }: { m: MenuEntry; linked?: boolean }) {
  const { t } = useTranslation();
  const now = m.doing ? t('Now: {{what}}', { what: m.doing })
    : m.next ? t('Next: {{what}} {{when}}', { what: m.next.title, when: formatted(m.next.at, { format: 'relative' }) }) : '';
  const busy = !!(m.errors || m.asks || m.fails || (m.running && !m.doing));
  return (
    <span className={s.state} data-card-state>
      <NavStatus m={{ ...m, running: m.doing ? 0 : m.running }} words />
      {m.fails && (linked && m.project ? <Fails m={m} line={failsLine(t, m.fails)} />
        : <Text size="xs" fw="var(--mantine-font-weight-medium)" c="red.7" lineClamp={2} data-card-fails={m.fails.times}>{failsLine(t, m.fails)}</Text>)}
      {(now || !busy) && <Text size="xs" fw="var(--mantine-font-weight-medium)" c="inherit" lineClamp={1}>{now || t('Nothing new')}</Text>}
    </span>
  );
}

// Fails is how a module's runs fail as a link over its card's own, to the module's Health.
function Fails({ m, line }: { m: MenuEntry; line: string }) {
  const health = { project: m.project, screen: 'settings', params: { tab: 'Health' } };
  return (
    <Anchor href={href(health)} onClick={() => opens(health)} size="xs" fw="var(--mantine-font-weight-medium)" c="red.7" underline="hover"
      lineClamp={2} className={s.fails} data-card-fails={m.fails?.times}>{line}</Anchor>
  );
}

// entryHref is the page a card of a module opens: its first screen, or the card that enables a draft.
export const entryHref = (e: MenuEntry) => (e.draft ? href({ screen: 'draft', params: { project: e.project ?? '' } })
  : href({ project: e.project, screen: (e.open ?? e.screens[0] ?? e.extra?.[0])?.name ?? 'settings' }));

// fits is the largest size of a module's widget a card of a size holds; none when it holds none, and the widget
// takes its first.
export function fits(sizes: string[] | undefined, w: number, h: number): string | undefined {
  let best: string | undefined;
  let area = 0;
  for (const m of sizes ?? []) {
    const [mw, mh] = m.split('x').map(Number);
    if (mw <= w && mh <= h && mw * mh > area) [best, area] = [m, mw * mh];
  }
  return best;
}
