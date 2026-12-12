import { Text, Title } from '@mantine/core';
import { useTranslation } from 'react-i18next';
import type { LayoutGet } from '../lib/frame.gen';
import { ActionButton } from '../ui/actions/ActionButton';
import { NamedIcon } from '../ui/NamedIcon';
import s from './apps.module.css';

type Starter = NonNullable<LayoutGet['starters']>[number];

// Starters are the modules deck offers on an empty desktop, as cards under one line of what deck is. spec: MOD-025
export function Starters({ list }: { list: Starter[] }) {
  const { t } = useTranslation();
  return (
    <section className={s.starters} data-starters>
      <Text size="lg" fw="var(--mantine-font-weight-medium)">{t('deck is your panel of digital workers: each module here is one. Start with a module:')}</Text>
      <div className={s.starterCards}>
        {list.map((m) => (
          <div key={m.name} className={s.starter} data-surface="card" data-starter={m.name}>
            <span className={s.widgetHead}><NamedIcon name={m.icon || 'box'} fallback={m.title} size="lg" /><Title order={3} size="h4">{m.title}</Title></span>
            {m.text && <Text size="sm" c="dimmed" lineClamp={4}>{m.text}</Text>}
            {/* A starter's Add is the one accent of its card. */}
            <span className={s.starterAdd}><ActionButton act={{ ...m.add, primary: true }} marks={{ 'data-starter-add': m.name }} /></span>
          </div>
        ))}
      </div>
    </section>
  );
}
