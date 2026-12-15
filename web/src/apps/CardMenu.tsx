import { useState } from 'react';
import { ActionIcon, Button, Menu, TextInput } from '@mantine/core';
import { IconCheck, IconDots, IconEyeOff, IconFolder, IconFolderPlus, IconFolderUp, IconFolderX } from '@tabler/icons-react';
import { useTranslation } from 'react-i18next';
import type { Action } from '../lib/catalog.gen';
import { MenuAction } from '../ui/actions/ActionsMenu';
import s from './apps.module.css';
import { least } from './layout';
import { glyph } from '../theme/scales';

// SIZES are the sizes a card takes from its menu, in cells.
const SIZES: [number, number][] = [[1, 1], [2, 1], [1, 2], [2, 2], [3, 2], [4, 2]];

// Sized is a card's size in cells and how its menu sets another, while the owner arranges the cards.
export interface Sized { w: number; h: number; cols: number; onSize: (id: string, w: number, h: number) => void }

// CardMenu is a card's menu while the owner arranges the cards, named by its module or folder: its pin to the dock,
// Deki's look, its size, its folder, out of its folder, or off the desktop; of a folder, its name and delete.
export function CardMenu({ id, of, size, pin, draw, opened, onOpened, folders, titleOf, onFolder, onOut, onHide, folder, onRename, onDelete }: {
  id: string; of: string; size?: Sized; pin?: Action; draw?: Action; opened: boolean; onOpened: (id: string | undefined) => void;
  folders?: string[]; titleOf?: (folder: string) => string; onFolder?: (folder: string) => void; onOut?: () => void; onHide?: () => void;
  folder?: string; onRename?: (name: string) => void; onDelete?: () => void;
}) {
  const { t } = useTranslation();
  const [name, setName] = useState('');
  const [title, setTitle] = useState(folder ?? '');
  const sizes = size ? SIZES.filter(([sw, sh]) => sw <= size.cols && sw >= least.w && sh >= least.h) : [];
  const onSize = size?.onSize;
  return (
    <Menu position="bottom-end" withinPortal shadow="md" closeOnItemClick opened={opened} onChange={(o) => onOpened(o ? id : undefined)}>
      <Menu.Target>
        <ActionIcon className={s.cardMenu} size="sm" variant="default" aria-label={t('{{name}} menu', { name: of })} data-card-menu={id}
          onPointerDown={(e) => e.stopPropagation()}><IconDots {...glyph('sm')} /></ActionIcon>
      </Menu.Target>
      {/* A press in the menu, drawn apart, reaches neither a drag of the card nor the desktop through React's tree. */}
      <Menu.Dropdown miw="var(--deck-size-tile-min)" data-card-menu-list={id} onPointerDown={(e) => e.stopPropagation()}>
        {pin && <MenuAction act={pin} onDone={() => onOpened(undefined)}
          marks={{ 'data-card-pin': id, 'data-pinned': (pin.params as { pinned?: boolean } | undefined)?.pinned === false || undefined }} />}
        {draw && <MenuAction act={draw} onDone={() => onOpened(undefined)} marks={{ 'data-widget-draw': id }} />}
        {onOut && <Menu.Item leftSection={<IconFolderUp {...glyph('sm')} />} onClick={onOut} data-out={id}>{t('Take out of the folder')}</Menu.Item>}
        {(pin || draw) && onSize && <Menu.Divider />}
        {onSize && <Menu.Label>{t('Size')}</Menu.Label>}
        {onSize && (
          <div className={s.sizes}>
            {sizes.map(([sw, sh]) => (
              <Button key={`${sw}x${sh}`} size="compact-xs" variant={sw === size?.w && sh === size?.h ? 'filled' : 'default'} onClick={() => onSize(id, sw, sh)} data-size={`${sw}x${sh}`}
                aria-pressed={sw === size?.w && sh === size?.h} aria-label={t('{{w}} by {{h}} cells', { w: sw, h: sh })}>{sw}×{sh}</Button>
            ))}
          </div>
        )}
        {onFolder && (
          <>
            <Menu.Divider />
            <Menu.Label>{t('Into a folder')}</Menu.Label>
            {(folders ?? []).map((f) => <Menu.Item key={f} leftSection={<IconFolder {...glyph('sm')} />} onClick={() => onFolder(f)} data-into={f}>{titleOf ? titleOf(f) : f}</Menu.Item>)}
            <div className={s.newFolder}>
              <TextInput size="xs" placeholder={t('New folder')} aria-label={t('New folder')} value={name} onChange={(e) => setName(e.currentTarget.value)}
                onKeyDown={(e) => { if (e.key === 'Enter' && name.trim()) onFolder(name.trim()); }} data-new-folder
                rightSection={<ActionIcon size="sm" variant="subtle" disabled={!name.trim()} onClick={() => onFolder(name.trim())} aria-label={t('New folder')}><IconFolderPlus {...glyph('sm')} /></ActionIcon>} />
            </div>
          </>
        )}
        {onHide && <><Menu.Divider /><Menu.Item leftSection={<IconEyeOff {...glyph('sm')} />} onClick={onHide} data-hide>{t('Remove from the desktop')}</Menu.Item></>}
        {onRename && (
          <>
            <Menu.Divider />
            <Menu.Label>{t('Rename')}</Menu.Label>
            <div className={s.newFolder}>
              <TextInput size="xs" aria-label={t('Rename')} value={title} onChange={(e) => setTitle(e.currentTarget.value)}
                onKeyDown={(e) => { if (e.key === 'Enter' && title.trim()) onRename(title.trim()); }} data-rename-folder={folder}
                rightSection={<ActionIcon size="sm" variant="subtle" disabled={!title.trim()} onClick={() => onRename(title.trim())} aria-label={t('Rename')}><IconCheck {...glyph('sm')} /></ActionIcon>} />
            </div>
          </>
        )}
        {onDelete && <><Menu.Divider /><Menu.Item leftSection={<IconFolderX {...glyph('sm')} />} onClick={onDelete} data-delete-folder={folder}>{t('Delete the folder')}</Menu.Item></>}
      </Menu.Dropdown>
    </Menu>
  );
}
