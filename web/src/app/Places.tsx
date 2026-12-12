import { Group } from '@mantine/core';
import { useTranslation } from 'react-i18next';
import { entryOf, isPlace, placesOf } from '../hooks/useMenu';
import { useMenuData } from '../screen/menu';
import { usePhone } from '../hooks/usePhone';
import { ModuleHead, ModuleMore } from './ModuleHead';
import { NamedIcon } from '../ui/NamedIcon';
import { href, usePlace } from './router';
import s from './shell.module.css';

// Places are the tabs of the screens of the module the owner is in; deck's and the master's are in the dock's gear.
// slot is where a screen puts the button of its side panel on a phone, at the end of the row.
export function Places({ slot }: { slot?: (el: HTMLElement | null) => void }) {
  const { t } = useTranslation();
  const route = usePlace();
  const menu = useMenuData();
  const phone = usePhone();
  const own = !!route.project && route.project !== menu.master?.project;
  const places = own ? placesOf(menu, route.project) : [];
  const entry = route.project ? entryOf(menu, route.project) : undefined;
  // On a phone the head of the screen names the module already.
  const head = entry && !phone ? <ModuleHead entry={entry} /> : null;
  const more = route.project && entry ? <ModuleMore entry={entry} /> : null;
  const end = <div ref={slot} className={s.slot} data-side-slot data-alone={(!head && !more) || undefined} />;
  // A module of one screen has no tab: its name is in the head.
  if (places.length < 2) return head || more ? <div className={s.placesRow}>{head}<Group gap="xs" wrap="nowrap" ml="auto">{end}{more}</Group></div> : end;
  return (
    <div className={s.placesRow}>
    {head}
    <nav className={s.places} aria-label={t('Screens')} data-places>
      {places.map((p) => (
        <a key={(p.project ?? '') + '/' + p.name} href={href({ project: p.project, screen: p.name })} className={s.place}
          aria-current={isPlace(p, route.project, route.screen) ? 'page' : undefined} data-active={isPlace(p, route.project, route.screen) || undefined}>
          <NamedIcon name={p.icon} fallback={p.title} size="sm" />
          <span>{p.title}</span>
        </a>
      ))}
    </nav>
    {end}
    {more}
    </div>
  );
}
