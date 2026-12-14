import { Card, Text } from '@mantine/core';
import { IconTrendingDown, IconTrendingUp } from '@tabler/icons-react';
import { useTranslation } from 'react-i18next';
import { change as signed, toneColor, type Shown } from '../lib/format';
import type { Data } from '../lib/catalog.gen';
import { Failed } from '../ui/actions/Failed';
import { usePress } from '../ui/actions/usePress';
import { NamedIcon } from '../ui/NamedIcon';
import { Pending } from '../ui/Pending';
import { Value } from '../ui/Value';
import b from './blocks.module.css';
import { plain, type BlockProps } from '../protocol/plain';
import s from './stat.module.css';
import { glyph } from '../theme/scales';

// stat is one number, with the icon it names in the color of its tone, and its title under it; a click opens what it
// counts.
export const statPlain = plain<Stated>('stat', (p, d) => <Stat p={p} d={d} />, { own: true });

type Stated = Shown & { period?: string };

// Change is the move of the value from the previous period, such as +12% for the week, in the tone of the stat.
function Change({ change, period, tone }: { change: number; period?: string; tone?: string | null }) {
  const Trend = change < 0 ? IconTrendingDown : IconTrendingUp;
  const pct = signed(change);
  return (
    <Text component="div" className={s.change} c={toneColor(tone) ?? 'dimmed'} data-stat-change={change}>
      {change !== 0 && <Trend {...glyph('sm')} aria-hidden />}<span>{pct}</span>{period && <span className={s.period}>{period}</span>}
    </Text>
  );
}

function Stat({ p, d }: { p: BlockProps & Stated; d?: Data }) {
  const { t } = useTranslation();
  const opens = d?.actions?.find((a) => a.screen);
  const { send, error, clear } = usePress(opens ?? {});
  const open = () => { if (opens) void send(); };
  // A number with nothing to count and no word of its own for that stands out of sight.
  if (d?.state === 'empty' && (d.quiet || !d.empty)) return null;
  let value;
  if (!d) value = <Pending />;
  else if (d.state === 'error') value = <Text span inherit c="red">{t('The source failed')}</Text>;
  else if (d.state === 'empty') value = <Text span inherit c="dimmed" fz="sm" fw="var(--mantine-font-weight-medium)" data-empty>{d.empty}</Text>;
  else value = <Value v={d.value} s={p} tone={d.tone} />;
  return (
    <Failed error={error} onClose={clear}>
      <Card className={`${b.block} ${s.stat}`} data-block data-surface="block" data-stat-block data-title={p.title} data-span={String(p.span ?? 1)} data-tone={d?.tone}
        data-opens={opens ? true : undefined} role={opens ? 'link' : undefined} tabIndex={opens ? 0 : undefined} onClick={open}
        onKeyDown={(e) => { if (opens && (e.key === 'Enter' || e.key === ' ')) { e.preventDefault(); open(); } }}>
        {p.icon && <span className={s.icon}><NamedIcon name={p.icon} fallback={p.title ?? ''} size="md" /></span>}
        <div className={s.body}>
          <Text component="div" className={s.value} data-stat>{value}</Text>
          {d?.state === 'ready' && typeof d.change === 'number' && <Change change={d.change} period={p.period} tone={d.tone} />}
          {p.title && <Text className={s.title} truncate>{p.title}</Text>}
          {p.description && <Text size="xs" c="dimmed" lineClamp={2} data-stat-description>{p.description}</Text>}
          {d?.state === 'error' && <Text size="xs" c="red" lineClamp={3} data-stat-error>{d.error}</Text>}
        </div>
      </Card>
    </Failed>
  );
}
