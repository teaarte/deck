import type { MouseEvent } from 'react';
import { ActionIcon, Menu, Text, Tooltip } from '@mantine/core';
import { IconArrowLeft, IconDots } from '@tabler/icons-react';
import { useTranslation } from 'react-i18next';
import type { MenuEntry } from '../hooks/useMenu';
import { useMenuOf } from '../screen/menu';
import { Cover } from '../ui/Cover';
import { DekiHead, useMascot } from '../ui/deki/Deki';
import { NamedIcon } from '../ui/NamedIcon';
import { backOut, href, opens, useOpened, usePlace } from './router';
import { useFolder } from './Toolbar';
import s from './shell.module.css';
import { control, glyph } from '../theme/scales';

// ModuleMark is the mark of a module: Deki's face for Deki while the mascot shows, else its cover, else its icon.
export function ModuleMark({ entry }: { entry: MenuEntry }) {
  const master = useMenuOf((m) => m.master?.project);
  const mascot = useMascot();
  if (mascot && entry.project && entry.project === master) return <DekiHead size={control('xs')} />;
  return entry.cover
    ? <Cover cover={{ light: entry.cover, dark: entry.cover_dark, color: entry.cover_color, dark_color: entry.cover_dark_color }} className={s.moduleCover} />
    : <span className={s.moduleIcon}><NamedIcon name={entry.icon} fallback={entry.title} size="sm" /></span>;
}

// ModuleBack is the arrow back by the name of the module: from its screen opened from another or from its Files and
// Settings back to where the owner came from, else from its Files and Settings to its screen, else to the desktop.
export function ModuleBack({ entry }: { entry: MenuEntry }) {
  const { t } = useTranslation();
  const route = usePlace();
  const opened = useOpened();
  const extra = (entry.extra ?? []).some((x) => x.name === route.screen);
  const first = entry.screens[0]?.name ?? entry.open?.name;
  const to = extra && first ? href({ project: entry.project, screen: first }) : href({ screen: 'apps' });
  return (
    <Tooltip label={t('Back')}>
      <ActionIcon component="a" href={to} variant="subtle" color="gray" size="sm" className={s.headButton}
        onClick={(e: MouseEvent) => { if (opened) { e.preventDefault(); backOut(); } }}
        aria-label={t('Back')} data-module-back>
        <IconArrowLeft {...glyph('sm')} />
      </ActionIcon>
    </Tooltip>
  );
}

// ModuleHead is the arrow back to the desktop and the mark and name of the module, a link to its first screen.
// spec: SCR-014, DSCR-015
export function ModuleHead({ entry }: { entry: MenuEntry }) {
  const route = usePlace();
  const path = useFolder();
  const first = entry.screens[0]?.name ?? entry.open?.name;
  return (
    <>
      {!route.record && !path && <ModuleBack entry={entry} />}
      <a className={s.moduleHead} href={first ? href({ project: entry.project, screen: first }) : undefined} data-module-head>
        <ModuleMark entry={entry} />
        <Text fw="var(--mantine-font-weight-bold)" size="sm" truncate>{entry.title}</Text>
      </a>
    </>
  );
}

// ModuleMore is the menu on the right of the head with the screens deck adds to every module but the one open and its
// Files, a tab of its settings.
export function ModuleMore({ entry }: { entry: MenuEntry }) {
  const { t } = useTranslation();
  const route = usePlace();
  const extra = (entry.extra ?? []).filter((x) => x.name !== route.screen && x.name !== 'documents');
  if (!extra.length || !entry.project) return null;
  return (
    <Menu position="bottom-end" withinPortal shadow="md">
      <Menu.Target>
        <ActionIcon variant="subtle" color="gray" size="sm"
          className={s.headButton} aria-label={t('More')} data-module-more>
          <IconDots {...glyph('sm')} />
        </ActionIcon>
      </Menu.Target>
      <Menu.Dropdown p="2xs" data-module-more-menu>
        {extra.map((x) => (
          <Menu.Item key={x.name} component="a" href={href({ project: entry.project, screen: x.name })}
            onClick={() => opens({ project: entry.project, screen: x.name })}
            leftSection={<NamedIcon name={x.icon} fallback={x.title} size="sm" />}
            data-module-place={x.name}>
            {x.title}
          </Menu.Item>
        ))}
      </Menu.Dropdown>
    </Menu>
  );
}
